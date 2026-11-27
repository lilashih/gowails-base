package test

import (
	"sync"
	"testing"

	"gbase/src/logger"
)

func TestLoggerConcurrentInitialize(t *testing.T) {
	var wg sync.WaitGroup
	errs := make(chan error, 20)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- logger.Initialize()
			_ = logger.GetLogDir()
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("logger.Initialize() 失敗：%v", err)
		}
	}

	if logger.Log == nil {
		t.Fatal("logger.Log 不應為 nil")
	}

	logger.Log.Println("測試寫入日誌")

	if err := logger.Close(); err != nil {
		t.Fatalf("logger.Close() 失敗：%v", err)
	}

	if logger.Log != nil {
		t.Fatal("logger.Close() 後 logger.Log 應為 nil")
	}
}
