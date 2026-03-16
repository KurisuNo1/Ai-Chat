import { useEffect, useRef, useState } from "react";

function resolveWebSocketBase() {
  const envBase = import.meta.env.VITE_WS_BASE;
  if (envBase) {
    return envBase.replace(/\/$/, "");
  }

  const protocol = window.location.protocol === "https:" ? "wss:" : "ws:";
  return `${protocol}//localhost:8080`;
}

export function useChatSocket({ userId, onEvent }) {
  const socketRef = useRef(null);
  const reconnectTimerRef = useRef(null);
  const onEventRef = useRef(onEvent);
  const [status, setStatus] = useState("idle");

  useEffect(() => {
    onEventRef.current = onEvent;
  }, [onEvent]);

  useEffect(() => {
    if (!userId) {
      return undefined;
    }

    let disposed = false;

    function connect() {
      if (disposed) {
        return;
      }

      setStatus("connecting");
      const socket = new WebSocket(
        `${resolveWebSocketBase()}/ws?userId=${encodeURIComponent(userId)}`
      );
      socketRef.current = socket;

      socket.onopen = () => {
        setStatus("connected");
      };

      socket.onmessage = (event) => {
        try {
          const payload = JSON.parse(event.data);
          onEventRef.current?.(payload);
        } catch {
          // Ignore malformed messages from the wire.
        }
      };

      socket.onerror = () => {
        setStatus("error");
      };

      socket.onclose = () => {
        socketRef.current = null;
        if (disposed) {
          setStatus("closed");
          return;
        }

        setStatus("reconnecting");
        reconnectTimerRef.current = window.setTimeout(connect, 1000);
      };
    }

    connect();

    return () => {
      disposed = true;
      if (reconnectTimerRef.current) {
        window.clearTimeout(reconnectTimerRef.current);
      }
      if (socketRef.current) {
        socketRef.current.close();
        socketRef.current = null;
      }
    };
  }, [userId]);

  function sendMessage(message) {
    if (!socketRef.current || socketRef.current.readyState !== WebSocket.OPEN) {
      throw new Error("WebSocket is not connected");
    }

    socketRef.current.send(
      JSON.stringify({
        event: "message.send",
        data: message
      })
    );
  }

  return { status, sendMessage };
}
