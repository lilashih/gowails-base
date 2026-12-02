package shortcut

import (
	"bytes"
	"encoding/binary"
	"errors"
	"strings"
	"unicode/utf16"
)

const (
	lnkHeaderSize = 0x4C

	// LinkFlags
	lnkHasLinkTargetIDList = 1 << 0
	lnkHasLinkInfo         = 1 << 1
	lnkHasName             = 1 << 2
	lnkHasRelativePath     = 1 << 3
	lnkHasWorkingDir       = 1 << 4
	lnkHasArguments        = 1 << 5
	lnkHasIconLocation     = 1 << 6
	lnkIsUnicode           = 1 << 7

	// LinkInfoFlags
	lnkVolumeIDAndLocalBasePath                = 1 << 0
	lnkCommonNetworkRelativeLinkAndPathSuffix = 1 << 1

	// ExtraData Block Signatures
	lnkEnvVarDataBlockSig        = 0xA0000001
	lnkPropertyStoreDataBlockSig = 0xA0000009
)

// MS-SHLLINK 規範定義的固定 CLSID: {00021401-0000-0000-C000-000000000046}
var lnkCLSID = []byte{
	0x01, 0x14, 0x02, 0x00,
	0x00, 0x00, 0x00, 0x00,
	0xC0, 0x00, 0x00, 0x00,
	0x00, 0x00, 0x00, 0x46,
}

// PKEY_Link_TargetParsingPath FormatID: {28636AA6-953D-11D2-B5D6-00C04FD918D0}
var pkeyTargetParsingPathFormatID = []byte{
	0xA6, 0x6A, 0x63, 0x28,
	0x3D, 0x95, 0xD2, 0x11,
	0xB5, 0xD6, 0x00, 0xC0,
	0x4F, 0xD9, 0x18, 0xD0,
}

// ParseWindowsShortcutBytes 解析 MS-SHLLINK (.lnk) 二進位內容並提取目標路徑
func ParseWindowsShortcutBytes(data []byte) (string, error) {
	if len(data) < lnkHeaderSize {
		return "", errors.New("無效的 .lnk 檔案：長度不足")
	}

	headerSize := binary.LittleEndian.Uint32(data[0:4])
	if headerSize != lnkHeaderSize || !bytes.Equal(data[4:20], lnkCLSID) {
		return "", errors.New("無效的 .lnk 檔案：標頭或 CLSID 不符")
	}

	linkFlags := binary.LittleEndian.Uint32(data[20:24])
	offset := lnkHeaderSize

	// 1. 跳過 LinkTargetIDList
	if linkFlags&lnkHasLinkTargetIDList != 0 {
		if offset+2 > len(data) {
			return "", errors.New("無效的 .lnk 檔案：IDList 長度欄位損毀")
		}
		idListSize := int(binary.LittleEndian.Uint16(data[offset : offset+2]))
		offset += 2
		if offset+idListSize > len(data) {
			return "", errors.New("無效的 .lnk 檔案：IDList 內容超出範圍")
		}
		offset += idListSize
	}

	var (
		localPathUnicode string
		localPathANSI    string
	)

	// 2. 解析 LinkInfo
	if linkFlags&lnkHasLinkInfo != 0 {
		if offset+4 > len(data) {
			return "", errors.New("無效的 .lnk 檔案：LinkInfo 長度欄位損毀")
		}
		linkInfoSize := int(binary.LittleEndian.Uint32(data[offset : offset+4]))
		if linkInfoSize < 0x1C || offset+linkInfoSize > len(data) {
			return "", errors.New("無效的 .lnk 檔案：LinkInfo 內容超出範圍")
		}

		linkInfo := data[offset : offset+linkInfoSize]
		localPathUnicode, localPathANSI = parseLnkLinkInfo(linkInfo)
		offset += linkInfoSize
	}

	// 3. 解析 StringData
	isUnicode := linkFlags&lnkIsUnicode != 0
	var relativePath string

	stringFlags := []uint32{
		lnkHasName,
		lnkHasRelativePath,
		lnkHasWorkingDir,
		lnkHasArguments,
		lnkHasIconLocation,
	}

	for _, flag := range stringFlags {
		if linkFlags&flag == 0 {
			continue
		}
		str, nextOffset, ok := readLnkCountedString(data, offset, isUnicode)
		if !ok {
			break
		}
		offset = nextOffset
		if flag == lnkHasRelativePath {
			relativePath = str
		}
	}

	// 4. 解析 ExtraData（取得 PropertyStore 的 Unicode 目標路徑或環境變數區塊）
	propTargetPath, envTargetPath := parseLnkExtraData(data, offset)

	// 依精確度決定最終目標路徑：
	// 優先使用 Unicode 絕對路徑，其次使用本機路徑或相對路徑
	for _, candidate := range []string{
		localPathUnicode,
		propTargetPath,
		localPathANSI,
		envTargetPath,
		relativePath,
	} {
		cleaned := strings.TrimSpace(candidate)
		if cleaned != "" {
			return cleaned, nil
		}
	}

	return "", errors.New("無法從 .lnk 檔案解析目標路徑")
}

func parseLnkLinkInfo(linkInfo []byte) (unicodePath string, ansiPath string) {
	if len(linkInfo) < 0x1C {
		return "", ""
	}

	headerSize := binary.LittleEndian.Uint32(linkInfo[4:8])
	infoFlags := binary.LittleEndian.Uint32(linkInfo[8:12])

	if infoFlags&lnkVolumeIDAndLocalBasePath != 0 {
		// 嘗試讀取 Unicode LocalBasePath 與 CommonPathSuffix
		if headerSize >= 0x24 && len(linkInfo) >= 0x24 {
			baseOffsetUni := int(binary.LittleEndian.Uint32(linkInfo[28:32]))
			suffixOffsetUni := int(binary.LittleEndian.Uint32(linkInfo[32:36]))
			baseUni := readUTF16NullTerminated(linkInfo, baseOffsetUni)
			suffixUni := readUTF16NullTerminated(linkInfo, suffixOffsetUni)
			unicodePath = joinLnkBaseAndSuffix(baseUni, suffixUni)
		}

		// 讀取 ANSI / UTF-8 LocalBasePath 與 CommonPathSuffix
		baseOffset := int(binary.LittleEndian.Uint32(linkInfo[16:20]))
		suffixOffset := int(binary.LittleEndian.Uint32(linkInfo[24:28]))
		baseStr := readANSINullTerminated(linkInfo, baseOffset)
		suffixStr := readANSINullTerminated(linkInfo, suffixOffset)
		ansiPath = joinLnkBaseAndSuffix(baseStr, suffixStr)
		return unicodePath, ansiPath
	}

	// 處理網路共用路徑 (UNC)
	if infoFlags&lnkCommonNetworkRelativeLinkAndPathSuffix != 0 {
		netOffset := int(binary.LittleEndian.Uint32(linkInfo[20:24]))
		suffixOffset := int(binary.LittleEndian.Uint32(linkInfo[24:28]))
		netName := parseLnkNetworkName(linkInfo, netOffset)
		suffixStr := readANSINullTerminated(linkInfo, suffixOffset)
		if netName != "" {
			ansiPath = joinLnkBaseAndSuffix(netName, suffixStr)
		}
	}

	return unicodePath, ansiPath
}

func parseLnkNetworkName(linkInfo []byte, netOffset int) string {
	if netOffset <= 0 || netOffset+20 > len(linkInfo) {
		return ""
	}
	netBlock := linkInfo[netOffset:]
	netSize := int(binary.LittleEndian.Uint32(netBlock[0:4]))
	if netSize < 20 || netSize > len(netBlock) {
		return ""
	}
	netBlock = netBlock[:netSize]
	netNameOffset := int(binary.LittleEndian.Uint32(netBlock[8:12]))
	if netNameOffset >= 0x14 && len(netBlock) >= 28 {
		netNameOffsetUni := int(binary.LittleEndian.Uint32(netBlock[20:24]))
		if uni := readUTF16NullTerminated(netBlock, netNameOffsetUni); uni != "" {
			return uni
		}
	}
	return readANSINullTerminated(netBlock, netNameOffset)
}

func joinLnkBaseAndSuffix(base, suffix string) string {
	if base == "" {
		return ""
	}
	if suffix == "" {
		return base
	}
	if strings.HasSuffix(base, `\`) || strings.HasPrefix(suffix, `\`) {
		return base + suffix
	}
	return base + `\` + suffix
}

func readLnkCountedString(data []byte, offset int, isUnicode bool) (string, int, bool) {
	if offset+2 > len(data) {
		return "", offset, false
	}
	charCount := int(binary.LittleEndian.Uint16(data[offset : offset+2]))
	offset += 2

	if isUnicode {
		byteCount := charCount * 2
		if offset+byteCount > len(data) {
			return "", offset, false
		}
		return decodeUTF16LE(data[offset : offset+byteCount]), offset + byteCount, true
	}

	if offset+charCount > len(data) {
		return "", offset, false
	}
	return decodeSystemANSI(data[offset : offset+charCount]), offset + charCount, true
}

func parseLnkExtraData(data []byte, offset int) (propTarget string, envTarget string) {
	for offset+4 <= len(data) {
		blockSize := int(binary.LittleEndian.Uint32(data[offset : offset+4]))
		if blockSize < 4 || offset+blockSize > len(data) {
			break
		}

		if blockSize >= 8 {
			sig := binary.LittleEndian.Uint32(data[offset+4 : offset+8])
			block := data[offset : offset+blockSize]

			switch sig {
			case lnkPropertyStoreDataBlockSig:
				if p := parseLnkPropertyStoreTarget(block[8:]); p != "" {
					propTarget = p
				}
			case lnkEnvVarDataBlockSig:
				if len(block) >= 788 {
					if u := readUTF16NullTerminated(block, 268); u != "" {
						envTarget = u
					} else if a := readANSINullTerminated(block, 8); a != "" {
						envTarget = a
					}
				}
			}
		}

		offset += blockSize
	}

	return propTarget, envTarget
}

// parseLnkPropertyStoreTarget 從 Serialized Property Store 提取 PKEY_Link_TargetParsingPath (PID 30, VT_LPWSTR)
func parseLnkPropertyStoreTarget(store []byte) string {
	pos := 0
	for pos+28 <= len(store) {
		storageSize := int(binary.LittleEndian.Uint32(store[pos : pos+4]))
		if storageSize < 28 || pos+storageSize > len(store) {
			break
		}

		// 檢查版本號 "1SPS" (0x53505331) 與 FormatID
		if string(store[pos+4:pos+8]) == "1SPS" && bytes.Equal(store[pos+8:pos+24], pkeyTargetParsingPathFormatID) {
			valPos := pos + 24
			storageEnd := pos + storageSize
			for valPos+9 <= storageEnd {
				valSize := int(binary.LittleEndian.Uint32(store[valPos : valPos+4]))
				if valSize < 9 || valPos+valSize > storageEnd {
					break
				}
				propID := binary.LittleEndian.Uint32(store[valPos+4 : valPos+8])
				// PID 30 = PKEY_Link_TargetParsingPath
				if propID == 30 && valPos+17 <= valPos+valSize {
					propType := binary.LittleEndian.Uint16(store[valPos+9 : valPos+11])
					// 0x001F = VT_LPWSTR
					if propType == 0x001F {
						strBytes := store[valPos+17 : valPos+valSize]
						if target := readUTF16NullTerminated(strBytes, 0); target != "" {
							return target
						}
					}
				}
				valPos += valSize
			}
		}

		pos += storageSize
	}

	return ""
}

func readANSINullTerminated(buf []byte, offset int) string {
	if offset < 0 || offset >= len(buf) {
		return ""
	}
	sub := buf[offset:]
	if idx := bytes.IndexByte(sub, 0); idx >= 0 {
		sub = sub[:idx]
	}
	if len(sub) == 0 {
		return ""
	}
	return decodeSystemANSI(sub)
}

func readUTF16NullTerminated(buf []byte, offset int) string {
	if offset < 0 || offset+2 > len(buf) {
		return ""
	}
	sub := buf[offset:]
	var u16 []uint16
	for i := 0; i+1 < len(sub); i += 2 {
		ch := binary.LittleEndian.Uint16(sub[i : i+2])
		if ch == 0 {
			break
		}
		u16 = append(u16, ch)
	}
	if len(u16) == 0 {
		return ""
	}
	return string(utf16.Decode(u16))
}

func decodeUTF16LE(buf []byte) string {
	count := len(buf) / 2
	if count == 0 {
		return ""
	}
	u16 := make([]uint16, 0, count)
	for i := 0; i+1 < len(buf); i += 2 {
		ch := binary.LittleEndian.Uint16(buf[i : i+2])
		if ch == 0 {
			break
		}
		u16 = append(u16, ch)
	}
	return string(utf16.Decode(u16))
}

func isWindowsDrivePath(p string) bool {
	if len(p) < 3 {
		return false
	}
	c := p[0]
	isAlpha := (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')
	return isAlpha && p[1] == ':' && (p[2] == '\\' || p[2] == '/')
}
