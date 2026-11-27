export type LogLevel = "debug" | "info" | "warn" | "error" | string;

export interface LiveLogEvent {
  level: LogLevel;
  message: string;
  timestamp: string;
}
