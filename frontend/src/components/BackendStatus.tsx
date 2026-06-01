import { useEffect, useState, useCallback, useRef } from "react";
import { Button, message, Popconfirm } from "antd";
import { CheckCircleFilled, CloseCircleFilled } from "@ant-design/icons";

const SIDECAR_URL = "http://127.0.0.1:15979/api/sidecar/health";
const RESTART_URL = "http://127.0.0.1:15979/api/sidecar/restart";
const POLL_INTERVAL = 10000;

export function BackendStatus() {
  const [online, setOnline] = useState(true);
  const [restarting, setRestarting] = useState(false);
  const timerRef = useRef<ReturnType<typeof setInterval> | null>(null);

  const check = useCallback(async () => {
    try {
      const resp = await fetch(SIDECAR_URL, { signal: AbortSignal.timeout(3000) });
      setOnline(resp.ok);
    } catch {
      setOnline(false);
    }
  }, []);

  useEffect(() => {
    check();
    timerRef.current = setInterval(check, POLL_INTERVAL);
    return () => {
      if (timerRef.current) clearInterval(timerRef.current);
    };
  }, [check]);

  const handleRestart = async () => {
    setRestarting(true);
    try {
      await fetch(RESTART_URL, {
        method: "POST",
        signal: AbortSignal.timeout(5000),
      });
      message.success("正在重启后端...");
    } catch {
      message.error("后端无法响应，请手动执行 start.bat");
    }
    setTimeout(() => setRestarting(false), 3000);
  };

  return (
    <div
      style={{
        position: "fixed",
        bottom: 6,
        left: 10,
        zIndex: 1000,
        display: "flex",
        alignItems: "center",
        gap: 6,
        fontSize: 12,
        color: online ? "#52c41a" : "#ff4d4f",
        background: "#fff",
        padding: "2px 8px",
        borderRadius: 4,
        boxShadow: "0 1px 3px rgba(0,0,0,0.12)",
        lineHeight: "20px",
      }}
    >
      {online ? (
        <CheckCircleFilled style={{ fontSize: 12 }} />
      ) : (
        <CloseCircleFilled style={{ fontSize: 12 }} />
      )}
      <span>{online ? "服务正常" : "服务断开"}</span>
      {!online && (
        <Popconfirm
          title="确认重启后端服务？"
          onConfirm={handleRestart}
          okText="重启"
          cancelText="取消"
        >
          <Button
            size="small"
            danger
            type="link"
            loading={restarting}
            style={{ fontSize: 11, padding: 0, height: 20 }}
          >
            启动后端
          </Button>
        </Popconfirm>
      )}
    </div>
  );
}
