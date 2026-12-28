const maxConnectionRetries = 3;

export function connectionFailure(message: Record<string, any>): Error | undefined {
  if (message.type !== "system" || message.subtype !== "api_retry") return undefined;
  if (message.error_status !== null || message.no_response || message.usage_limit) return undefined;
  if (message.attempt < maxConnectionRetries) return undefined;
  return new Error("Claude connection error: cannot reach api.anthropic.com");
}
