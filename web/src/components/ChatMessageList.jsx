import MessageItem from "./MessageItem";

export default function ChatMessageList({ currentUserId, messages, attachments, usersById }) {
  if (messages.length === 0) {
    return <div className="empty-state">No messages yet. Start the conversation.</div>;
  }

  return (
    <div className="message-list">
      {messages.map((message) => (
        (() => {
          const sender = usersById[message.senderId];
          const senderName = sender?.displayName || "Unknown";
          const senderAvatar = senderName.slice(0, 1).toUpperCase();
          return (
        <MessageItem
          key={message.id}
          message={message}
          isOwn={message.senderId === currentUserId}
          attachments={attachments}
          senderName={senderName}
          senderAvatar={senderAvatar}
        />
          );
        })()
      ))}
    </div>
  );
}
