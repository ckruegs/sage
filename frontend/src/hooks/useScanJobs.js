import { useEffect, useRef, useState, useCallback } from "react";

const WS_URL =
  (typeof process !== "undefined" && process.env?.REACT_APP_WS_URL) ||
  (process.env.NODE_ENV === "production"
    ? `${window.location.protocol === "https:" ? "wss" : "ws"}://${window.location.host}`
    : "ws://localhost:8080");

// useScanJobs maintains a live map of job_id -> job status, updated via
// websocket push from the backend. Connection is established lazily on
// mount and torn down on unmount.
export default function useScanJobs() {
  const [jobs, setJobs] = useState({});
  const wsRef = useRef(null);

  useEffect(() => {
    const token = localStorage.getItem("sage_token");
    if (!token) return;

    let cancelled = false;

    const connect = () => {
      const ws = new WebSocket(
        `${WS_URL}/ws?token=${encodeURIComponent(token)}`,
      );
      wsRef.current = ws;

      ws.onmessage = (event) => {
        try {
          const update = JSON.parse(event.data);
          if (!update.job_id) return;
          setJobs((prev) => ({ ...prev, [update.job_id]: update }));
        } catch {
          // ignore malformed messages
        }
      };

      ws.onclose = () => {
        if (!cancelled) {
          // basic reconnect after a short delay
          setTimeout(connect, 2000);
        }
      };

      ws.onerror = () => {
        ws.close();
      };
    };

    connect();

    return () => {
      cancelled = true;
      wsRef.current?.close();
    };
  }, []);

  // clearJob removes a finished job from local state (e.g. after the user
  // dismisses it or it's been displayed long enough).
  const clearJob = useCallback((jobId) => {
    setJobs((prev) => {
      const next = { ...prev };
      delete next[jobId];
      return next;
    });
  }, []);

  return { jobs, clearJob };
}
