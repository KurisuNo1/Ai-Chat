import { useState } from "react";

export default function ChatInput({ disabled, onSendText, onSendFile }) {
  const [text, setText] = useState("");
  const [uploading, setUploading] = useState(false);

  async function handleSubmit(event) {
    event.preventDefault();
    const value = text.trim();
    if (!value || disabled) {
      return;
    }

    await onSendText(value);
    setText("");
  }

  async function handleFileChange(event) {
    const file = event.target.files?.[0];
    event.target.value = "";
    if (!file || disabled) {
      return;
    }

    setUploading(true);
    try {
      await onSendFile(file);
    } finally {
      setUploading(false);
    }
  }

  return (
    <form className="chat-input" onSubmit={handleSubmit}>
      <label className="upload-button">
        <input type="file" onChange={handleFileChange} disabled={disabled || uploading} hidden />
        {uploading ? "Uploading..." : "Attach"}
      </label>
      <input
        className="message-field"
        value={text}
        onChange={(event) => setText(event.target.value)}
        placeholder="Type a message"
        disabled={disabled}
      />
      <button className="send-button" type="submit" disabled={disabled}>
        Send
      </button>
    </form>
  );
}
