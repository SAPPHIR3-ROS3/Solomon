export function WidgetNotice({ text }: { text: string }) {
  return (
    <div className="chat-widget-notice" role="note">
      <svg aria-hidden="true" viewBox="0 0 24 24"><path d="m21.7 18-8-14a2 2 0 0 0-3.4 0l-8 14A2 2 0 0 0 4 21h16a2 2 0 0 0 1.7-3Z" /><path d="M12 9v4M12 17h.01" /></svg>
      <span>{text}</span>
    </div>
  );
}
