import type { ChatImage } from "./chatTypes";
import "./videos.css";

export function ChatVideos({ videos }: { videos: Pick<ChatImage, "name" | "url">[] }) {
  return (
    <div className="chat-videos">
      {videos.map(video => <video aria-label={video.name} controls key={video.url} playsInline preload="metadata" src={video.url} />)}
    </div>
  );
}
