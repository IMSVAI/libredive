import { memo } from "react";
import Markdown from "react-markdown";
import remarkGfm from "remark-gfm";
import { remarkLiteralLinks } from "./autolinks";
import "./agent-chat.css";
export type ChatMessage = {
  id: string;
  role: "user" | "agent" | "system" | "permission" | "tool";
  text: string;
  streamId?: string;
  usageLimit?: boolean;
  requestId?: string | number;
  options?: Array<{ optionId: string; kind?: string; name: string }>;
  toolStatus?: "pending" | "in_progress" | "completed" | "failed";
  toolKind?: string;
  details?: string;
  attachments?: string[];
  /** Image URLs to show with the line: previews while it is still sending. */
  images?: string[];
};
const gfm: [typeof remarkGfm, { singleTilde: boolean }] = [remarkGfm, { singleTilde: false }];
function AgentMessage({
  message,
  separated,
  queued = false,
  onPermission,
}: {
  message: ChatMessage;
  separated: boolean;
  /** The daemon is still holding this prompt behind the running turn. */
  queued?: boolean;
  onPermission: (message: ChatMessage, optionId: string) => void;
}) {
  const shownText = message.text;
  const images = message.images || [];
  return (
    <article
      className={`chat-message ${message.role}${separated ? " separated" : ""}${queued ? " queued" : ""}${message.toolStatus ? ` status-${message.toolStatus}` : ""}`}
    >
      {message.role === "tool" && (
        <span className="tool-pulse" aria-hidden="true" />
      )}
      {message.role === "tool" && (
        <div className="tool-heading">
          <span>{message.toolKind || "tool"}</span>
          {message.toolStatus && (
            <span>{message.toolStatus.replace("_", " ")}</span>
          )}
        </div>
      )}
      <div className="message-content">
        {message.role === "agent" ? (
          <Markdown
            remarkPlugins={[gfm, remarkLiteralLinks]}
            components={{
              a: ({ href, children }) => {
                const target = String(href || "");
                // Anything else is somewhere else, and leaving the page to get
                // there would take the conversation with it.
                return (
                  <a href={target} target="_blank" rel="noreferrer noopener">
                    {children}
                  </a>
                );
              },
            }}
          >
            {message.text}
          </Markdown>
        ) : (
          shownText
        )}
      </div>
      {!!images.length && (
        <div className="sent-images">
          {images.map((url) => (
            <a key={url} href={url} target="_blank" rel="noreferrer noopener">
              <img src={url} alt="Attached image" loading="lazy" />
            </a>
          ))}
        </div>
      )}
      {queued && (
        <div className="turn-note">
          <i className="fa fa-clock-o" aria-hidden="true" />
          Queued · the agent starts this when the current turn ends
        </div>
      )}
      {!!message.attachments?.length && (
        <div className="sent-attachments">
          {message.attachments.map((name) => (
            <span key={name}>
              <i className="fa fa-picture-o" /> {name}
            </span>
          ))}
        </div>
      )}
      {message.details && (
        <details
          className="tool-details"
          open={message.toolStatus === "failed"}
        >
          <summary>Details</summary>
          <pre>{message.details}</pre>
        </details>
      )}
      {message.role === "permission" && (
        <div className="permission-actions">
          {permissionOptions(message).map((option) => (
            <button
              key={option.optionId}
              onClick={() => onPermission(message, option.optionId)}
            >
              {option.name}
            </button>
          ))}
        </div>
      )}
    </article>
  );
}

// Parsing Markdown is what makes a message costly, and the page renders again
// with every key typed into the composer. Only a message that changed is drawn
// again, so whatever is passed in has to keep its identity between renders.
export default memo(AgentMessage);

export function permissionOptions(message:ChatMessage):NonNullable<ChatMessage['options']>{ return (message.options?.length
            ? message.options
            : [
                { optionId: "allow_once", name: "Allow once" },
                { optionId: "reject_once", name: "Reject" },
              ]
          ); }
