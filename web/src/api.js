async function readError(response, fallback) {
  const data = await response.json().catch(() => ({}));
  return data.error || fallback;
}

export async function registerUser(payload) {
  const response = await fetch("/api/auth/register", {
    method: "POST",
    headers: {
      "Content-Type": "application/json"
    },
    body: JSON.stringify(payload)
  });

  if (!response.ok) {
    const fallback = response.status === 409 ? "Username already exists" : "Failed to register";
    throw new Error(await readError(response, fallback));
  }

  return response.json();
}

export async function loginUser(payload) {
  const response = await fetch("/api/auth/login", {
    method: "POST",
    headers: {
      "Content-Type": "application/json"
    },
    body: JSON.stringify(payload)
  });

  if (!response.ok) {
    const fallback = response.status === 401 ? "Invalid username or password" : "Failed to login";
    throw new Error(await readError(response, fallback));
  }

  return response.json();
}

export async function listUsers(excludeUserId) {
  const response = await fetch(`/api/users?excludeUserId=${encodeURIComponent(excludeUserId || "")}`);
  if (!response.ok) {
    throw new Error("Failed to load users");
  }

  const data = await response.json();
  return data.items ?? [];
}

export async function createConversation({ name, kind, memberIds }) {
  const response = await fetch("/api/conversations", {
    method: "POST",
    headers: {
      "Content-Type": "application/json"
    },
    body: JSON.stringify({ name, kind, memberIds })
  });

  if (!response.ok) {
    throw new Error("Failed to create conversation");
  }

  return response.json();
}

export async function listConversations(userId) {
  const response = await fetch(`/api/conversations?userId=${encodeURIComponent(userId)}`);
  if (!response.ok) {
    throw new Error("Failed to load conversations");
  }

  const data = await response.json();
  return data.items ?? [];
}

export async function listMessages(conversationId) {
  const response = await fetch(`/api/messages?conversationId=${conversationId}`);
  if (!response.ok) {
    throw new Error("Failed to load messages");
  }

  const data = await response.json();
  return data.items ?? [];
}

export async function uploadFile(uploaderId, file) {
  const formData = new FormData();
  formData.append("uploaderId", uploaderId);
  formData.append("file", file);

  const response = await fetch("/api/files/upload", {
    method: "POST",
    body: formData
  });

  if (!response.ok) {
    const data = await response.json().catch(() => ({}));
    throw new Error(data.error || "File upload failed");
  }

  return response.json();
}
