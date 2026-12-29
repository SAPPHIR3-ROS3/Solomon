export function failureStatus(message: string): number {
  if (message.includes("diverged") || message.includes("cannot import") || message.includes("unsupported content")) return 422;
  if (message.includes("is not logged in")) return 401;
  if (message.includes("is shutting down")) return 503;
  const reported = Number(/\bAPI Error:? \(?([45]\d\d)\b/i.exec(message)?.[1]);
  if (reported) return reported;
  if (/prompt is too long|credit balance is too low|issue with the selected model/i.test(message)) return 400;
  return 502;
}
