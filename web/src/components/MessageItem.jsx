function resolveAttachmentUrl(message, attachments) {
  if (!message.attachmentId) {
    return "";
  }

  if (message.attachment?.url) {
    return message.attachment.url;
  }

  const attachment = attachments[message.attachmentId];
  return attachment?.url || "";
}

export default function MessageItem({ message, isOwn, attachments, senderName, senderAvatar }) {
  const attachmentUrl = resolveAttachmentUrl(message, attachments);
  const time = new Date(message.createdAt).toLocaleTimeString([], {
    hour: "2-digit",
    minute: "2-digit"
  });

  return (
    <div className={`message-item ${isOwn ? "own" : ""}`}>
      <div className="message-row">
        <div className="message-avatar">{senderAvatar}</div>
        <div className="message-content">
          <div className="message-meta">
            <span>{senderName}</span>
            <span>{time}</span>
          </div>
          {message.text ? <div className="message-bubble">{message.text}</div> : null}
          {message.type === "image" && attachmentUrl ? (
            <a href={attachmentUrl} target="_blank" rel="noreferrer">
              <img className="image-preview" src={attachmentUrl} alt={message.text || "uploaded"} />
            </a>
          ) : null}
          {(message.type === "pdf" || message.type === "file") && attachmentUrl ? (
            <a className="file-link" href={attachmentUrl} target="_blank" rel="noreferrer" download>
              Download attachment
            </a>
          ) : null}
        </div>
      </div>
    </div>
  );
}
