import { useEffect, useMemo, useState } from "react";
import {
  createConversation,
  listConversations,
  listMessages,
  listUsers,
  loginUser,
  registerUser,
  uploadFile
} from "./api";
import { useChatSocket } from "./hooks/useChatSocket";
import ChatInput from "./components/ChatInput";
import ChatMessageList from "./components/ChatMessageList";

function inferMessageType(file) {
  if (file.type.startsWith("image/")) {
    return "image";
  }
  if (file.type === "application/pdf") {
    return "pdf";
  }
  return "file";
}

function isOptimisticMatch(existing, incoming) {
  return (
    String(existing.id || "").startsWith("local-") &&
    existing.conversationId === incoming.conversationId &&
    existing.senderId === incoming.senderId &&
    existing.type === incoming.type &&
    existing.text === incoming.text &&
    (existing.attachmentId || "") === (incoming.attachmentId || "")
  );
}

function LoginScreen({ onAuthenticated }) {
  const [mode, setMode] = useState("login");
  const [form, setForm] = useState({
    username: "",
    displayName: "",
    password: "",
    confirmPassword: ""
  });
  const [error, setError] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [notice, setNotice] = useState("");

  async function handleSubmit(event) {
    event.preventDefault();
    setSubmitting(true);
    setError("");
    setNotice("");

    const username = form.username.trim();
    const displayName = form.displayName.trim();
    const password = form.password;

    if (!username || !password) {
      setSubmitting(false);
      setError("Username and password are required");
      return;
    }

    if (mode === "register") {
      if (!displayName) {
        setSubmitting(false);
        setError("Display name is required");
        return;
      }
      if (password.length < 6) {
        setSubmitting(false);
        setError("Password must be at least 6 characters");
        return;
      }
      if (password !== form.confirmPassword) {
        setSubmitting(false);
        setError("Passwords do not match");
        return;
      }
    }

    try {
      const action = mode === "login" ? loginUser : registerUser;
      const result = await action({
        username,
        displayName,
        password
      });
      if (mode === "register") {
        setNotice("Account created successfully. Signing you in...");
      }
      onAuthenticated(result.user);
    } catch (err) {
      setError(err.message);
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <div className="login-shell">
      <div className="login-card">
        <div className="login-copy">
          <span className="eyebrow">Realtime Messaging</span>
          <h1>Connect like a team chat app</h1>
          <p>Sign in with an account and jump into direct messages or group conversations.</p>
          <div className="demo-tip">Register a real account first, then sign in and start chatting.</div>
        </div>

        <form className="login-form" onSubmit={handleSubmit}>
          <div className="mode-switch">
            <button
              type="button"
              className={mode === "login" ? "active" : ""}
              onClick={() => setMode("login")}
            >
              Login
            </button>
            <button
              type="button"
              className={mode === "register" ? "active" : ""}
              onClick={() => setMode("register")}
            >
              Register
            </button>
          </div>

          <input
            placeholder="Username"
            value={form.username}
            onChange={(event) => setForm((prev) => ({ ...prev, username: event.target.value }))}
          />
          {mode === "register" ? (
            <>
              <input
                placeholder="Display name"
                value={form.displayName}
                onChange={(event) => setForm((prev) => ({ ...prev, displayName: event.target.value }))}
              />
              <input
                type="password"
                placeholder="Confirm password"
                value={form.confirmPassword}
                onChange={(event) => setForm((prev) => ({ ...prev, confirmPassword: event.target.value }))}
              />
            </>
          ) : null}
          <input
            type="password"
            placeholder="Password"
            value={form.password}
            onChange={(event) => setForm((prev) => ({ ...prev, password: event.target.value }))}
          />
          {error ? <div className="error-banner">{error}</div> : null}
          {notice ? <div className="notice-banner">{notice}</div> : null}
          <button type="submit" disabled={submitting}>
            {submitting ? "Submitting..." : mode === "login" ? "Login" : "Create Account"}
          </button>
        </form>
      </div>
    </div>
  );
}

function ConversationComposer({ currentUser, users, onCreate, existingDirectConversationForUser }) {
  const [kind, setKind] = useState("direct");
  const [name, setName] = useState("");
  const [selected, setSelected] = useState([]);
  const [creating, setCreating] = useState(false);
  const [error, setError] = useState("");

  function toggleUser(userId) {
    setSelected((prev) =>
      prev.includes(userId) ? prev.filter((item) => item !== userId) : [...prev, userId]
    );
  }

  async function handleSubmit(event) {
    event.preventDefault();
    setError("");

    if (selected.length === 0) {
      setError("Select at least one contact");
      return;
    }

    if (kind === "group" && !name.trim()) {
      setError("Group name is required");
      return;
    }

    if (kind === "direct" && selected.length === 1) {
      const existing = existingDirectConversationForUser(selected[0]);
      if (existing) {
        setSelected([]);
        onCreate(existing);
        return;
      }
    }

    setCreating(true);
    try {
      const conversation = await createConversation({
        name: kind === "group" ? name.trim() : "",
        kind,
        memberIds: [currentUser.id, ...selected]
      });
      setName("");
      setSelected([]);
      onCreate(conversation);
    } catch (err) {
      setError(err.message);
    } finally {
      setCreating(false);
    }
  }

  return (
    <form className="composer-card" onSubmit={handleSubmit}>
      <div className="composer-header">
        <h3>New Chat</h3>
        <div className="kind-toggle">
          <button
            type="button"
            className={kind === "direct" ? "active" : ""}
            onClick={() => setKind("direct")}
          >
            Direct
          </button>
          <button
            type="button"
            className={kind === "group" ? "active" : ""}
            onClick={() => setKind("group")}
          >
            Group
          </button>
        </div>
      </div>

      {kind === "group" ? (
        <input
          placeholder="Group name"
          value={name}
          onChange={(event) => setName(event.target.value)}
        />
      ) : null}

      <div className="user-picker">
        {users.map((user) => (
          <label key={user.id} className={`user-chip ${selected.includes(user.id) ? "selected" : ""}`}>
            <input
              type="checkbox"
              checked={selected.includes(user.id)}
              onChange={() => toggleUser(user.id)}
            />
            <span>{user.displayName}</span>
            <small>@{user.username}</small>
          </label>
        ))}
      </div>

      {error ? <div className="error-banner">{error}</div> : null}
      <button type="submit" disabled={creating}>
        {creating ? "Creating..." : kind === "group" ? "Create Group" : "Start Chat"}
      </button>
    </form>
  );
}

export default function App() {
  const [currentUser, setCurrentUser] = useState(null);
  const [users, setUsers] = useState([]);
  const [conversations, setConversations] = useState([]);
  const [activeConversation, setActiveConversation] = useState(null);
  const [messagesByConversation, setMessagesByConversation] = useState({});
  const [attachments, setAttachments] = useState({});
  const [error, setError] = useState("");

  const { status, sendMessage } = useChatSocket({
    userId: currentUser?.id,
    onEvent: (payload) => {
      if (payload.event === "conversation.created") {
        const conversation = payload.data;
        setConversations((prev) => {
          if (prev.some((item) => item.id === conversation.id)) {
            return prev;
          }
          return [conversation, ...prev];
        });
        return;
      }

      if (payload.event !== "message.receive") {
        return;
      }

      const message = payload.data;
      if (!message?.conversationId) {
        return;
      }

      setConversations((prev) => {
        const existing = prev.find((item) => item.id === message.conversationId);
        if (!existing) {
          return prev;
        }
        return [existing, ...prev.filter((item) => item.id !== existing.id)];
      });

      setMessagesByConversation((prev) => {
        const existingMessages = prev[message.conversationId] || [];
        if (existingMessages.some((item) => item.id === message.id)) {
          return prev;
        }

        const optimisticIndex = existingMessages.findIndex((item) => isOptimisticMatch(item, message));
        let nextMessages;
        if (optimisticIndex >= 0) {
          nextMessages = [...existingMessages];
          nextMessages[optimisticIndex] = message;
        } else {
          nextMessages = [...existingMessages, message];
        }

        return {
          ...prev,
          [message.conversationId]: nextMessages
        };
      });
    }
  });

  const activeMessages = activeConversation ? messagesByConversation[activeConversation.id] || [] : [];
  const usersById = useMemo(() => {
    const map = {};
    if (currentUser) {
      map[currentUser.id] = currentUser;
    }
    users.forEach((user) => {
      map[user.id] = user;
    });
    return map;
  }, [currentUser, users]);
  const sortedMessages = useMemo(
    () => [...activeMessages].sort((a, b) => new Date(a.createdAt) - new Date(b.createdAt)),
    [activeMessages]
  );

  useEffect(() => {
    if (!currentUser) {
      return;
    }

    Promise.all([listUsers(currentUser.id), listConversations(currentUser.id)])
      .then(([userItems, conversationItems]) => {
        setUsers(userItems);
        setConversations(conversationItems);
        setMessagesByConversation({});
        setActiveConversation((prev) => {
          if (prev) {
            return conversationItems.find((item) => item.id === prev.id) || conversationItems[0] || null;
          }
          return conversationItems[0] || null;
        });
      })
      .catch((err) => setError(err.message));
  }, [currentUser]);

  useEffect(() => {
    if (!activeConversation) {
      return;
    }

    listMessages(activeConversation.id)
      .then((items) =>
        setMessagesByConversation((prev) => ({
          ...prev,
          [activeConversation.id]: items
        }))
      )
      .catch((err) => setError(err.message));
  }, [activeConversation]);

  function resolveConversationTitle(conversation) {
    if (conversation.name) {
      return conversation.name;
    }

    const peer = users.find(
      (user) => conversation.memberIds.includes(user.id) && user.id !== currentUser?.id
    );
    return peer ? peer.displayName : "Direct Chat";
  }

  function findExistingDirectConversation(targetUserId) {
    return conversations.find((conversation) => {
      if (conversation.kind !== "direct") {
        return false;
      }

      const members = [...conversation.memberIds].sort();
      const expected = [currentUser.id, targetUserId].sort();
      return members.length === expected.length && members.every((memberId, index) => memberId === expected[index]);
    });
  }

  function getConversationPreview(conversation) {
    const items = messagesByConversation[conversation.id] || [];
    const last = [...items].sort((a, b) => new Date(a.createdAt) - new Date(b.createdAt)).at(-1);
    if (!last) {
      return conversation.kind === "group" ? `${conversation.memberIds.length} members` : "Direct message";
    }
    if (last.type === "text") {
      return last.text;
    }
    return last.text || "Attachment";
  }

  async function handleSendText(text) {
    const optimisticMessage = {
      id: `local-${Date.now()}`,
      conversationId: activeConversation.id,
      senderId: currentUser.id,
      type: "text",
      text,
      createdAt: new Date().toISOString()
    };

    setMessagesByConversation((prev) => ({
      ...prev,
      [activeConversation.id]: [...(prev[activeConversation.id] || []), optimisticMessage]
    }));

    sendMessage({
      conversationId: activeConversation.id,
      senderId: currentUser.id,
      type: "text",
      text
    });
  }

  async function handleSendFile(file) {
    const attachment = await uploadFile(currentUser.id, file);
    setAttachments((prev) => ({
      ...prev,
      [attachment.id]: attachment
    }));

    const optimisticMessage = {
      id: `local-${Date.now()}`,
      conversationId: activeConversation.id,
      senderId: currentUser.id,
      type: inferMessageType(file),
      text: file.name,
      attachmentId: attachment.id,
      createdAt: new Date().toISOString()
    };

    setMessagesByConversation((prev) => ({
      ...prev,
      [activeConversation.id]: [...(prev[activeConversation.id] || []), optimisticMessage]
    }));

    sendMessage({
      conversationId: activeConversation.id,
      senderId: currentUser.id,
      type: inferMessageType(file),
      text: file.name,
      attachmentId: attachment.id
    });
  }

  if (!currentUser) {
    return <LoginScreen onAuthenticated={setCurrentUser} />;
  }

  return (
    <div className="wechat-shell">
      <aside className="account-rail">
        <div className="avatar-badge">{currentUser.displayName.slice(0, 1).toUpperCase()}</div>
        <div className="account-meta">
          <strong>{currentUser.displayName}</strong>
          <span>@{currentUser.username}</span>
        </div>
        <button className="ghost-button" onClick={() => setCurrentUser(null)}>
          Logout
        </button>
      </aside>

      <section className="conversation-rail">
        <div className="rail-header">
          <div>
            <h2>Chats</h2>
            <p>{conversations.length} conversations</p>
          </div>
          <span className={`status-pill ${status}`}>{status}</span>
        </div>

        <ConversationComposer
          currentUser={currentUser}
          users={users}
          onCreate={(conversation) => {
            setConversations((prev) => {
              if (prev.some((item) => item.id === conversation.id)) {
                return prev;
              }
              return [conversation, ...prev];
            });
            setActiveConversation(conversation);
          }}
          existingDirectConversationForUser={findExistingDirectConversation}
        />

        <div className="conversation-list">
          {conversations.map((conversation) => (
            <button
              key={conversation.id}
              className={`conversation-item ${activeConversation?.id === conversation.id ? "active" : ""}`}
              onClick={() => setActiveConversation(conversation)}
            >
              <div className="conversation-title">{resolveConversationTitle(conversation)}</div>
              <div className="conversation-subtitle">{getConversationPreview(conversation)}</div>
            </button>
          ))}
        </div>
      </section>

      <main className="chat-panel">
        {activeConversation ? (
          <>
            <div className="chat-header">
              <div>
                <h2>{resolveConversationTitle(activeConversation)}</h2>
                <p>
                  {activeConversation.kind === "group"
                    ? `${activeConversation.memberIds.length} members in group`
                    : "Private conversation"}
                </p>
              </div>
            </div>

            {error ? <div className="error-banner">{error}</div> : null}

            <ChatMessageList
              currentUserId={currentUser.id}
              messages={sortedMessages}
              attachments={attachments}
              usersById={usersById}
            />

            <ChatInput
              disabled={!activeConversation || status !== "connected"}
              onSendText={handleSendText}
              onSendFile={handleSendFile}
            />
          </>
        ) : (
          <div className="chat-empty">
            <h2>Choose a conversation</h2>
            <p>Create a direct chat or group chat from the left panel to start messaging.</p>
          </div>
        )}
      </main>
    </div>
  );
}
