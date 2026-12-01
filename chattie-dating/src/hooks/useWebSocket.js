import { useEffect, useRef, useCallback, useState } from 'react';
import { useAppStore } from '../store/useAppStore';
import { normalizeMediaUrl } from '../api/client';
import { WEBSOCKET_URL } from '../config/backend';

/**
 * Connects direct messaging to the backend's native JSON WebSocket protocol.
 */
export const useWebSocket = (roomId) => {
  const [isConnected, setIsConnected] = useState(false);
  const socketRef = useRef(null);
  const reconnectTimerRef = useRef(null);
  const token = useAppStore((state) => state.token);
  const user = useAppStore((state) => state.user);
  const addMessage = useAppStore((state) => state.addMessage);
  const setSocketStatus = useAppStore((state) => state.setSocketStatus);

  useEffect(() => {
    let disposed = false;
    let reconnectAttempts = 0;

    if (!token || !roomId) {
      setIsConnected(false);
      setSocketStatus(false);
      return undefined;
    }

    const connect = () => {
      if (disposed) return;
      const url = new URL(WEBSOCKET_URL);
      url.searchParams.set('target_id', roomId);
      url.searchParams.set('token', token.replace(/^Bearer\s+/, ''));

      const socket = new WebSocket(url);
      socketRef.current = socket;

      socket.onopen = () => {
        reconnectAttempts = 0;
        setIsConnected(true);
        setSocketStatus(true);
        socket.send(JSON.stringify({ type: 'read_receipt', target_id: roomId }));
      };

      socket.onmessage = (event) => {
        try {
          const incoming = JSON.parse(event.data);
          if (incoming.type !== 'chat' || incoming.sender_id === user?.id) return;
          if (incoming.id) {
            socket.send(JSON.stringify({
              type: 'delivered_receipt',
              target_id: incoming.sender_id,
              message_id: incoming.id,
            }));
          }
          addMessage({
            id: incoming.id || incoming.client_message_id || `${Date.now()}`,
            text: incoming.content || incoming.text || '',
            media: normalizeMediaUrl(incoming.media) || null,
            time: incoming.created_at
              ? new Date(incoming.created_at).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
              : new Date().toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }),
            isMe: false,
            status: 'delivered',
            type: incoming.message_kind || 'text',
          });
        } catch (error) {
          console.error('Could not parse an incoming chat message:', error);
        }
      };

      socket.onclose = () => {
        const wasCurrentSocket = socketRef.current === socket;
        if (wasCurrentSocket) {
          socketRef.current = null;
          setIsConnected(false);
          setSocketStatus(false);
        }
        if (!disposed) {
          reconnectAttempts += 1;
          const delay = Math.min(1000 * (2 ** Math.min(reconnectAttempts, 5)), 30000);
          reconnectTimerRef.current = window.setTimeout(connect, delay);
        }
      };

      socket.onerror = (error) => {
        console.error('Direct chat WebSocket error:', error);
        socket.close();
      };
    };

    connect();

    return () => {
      disposed = true;
      window.clearTimeout(reconnectTimerRef.current);
      socketRef.current?.close(1000, 'Chat view closed');
      socketRef.current = null;
      setIsConnected(false);
      setSocketStatus(false);
    };
  }, [roomId, token, user?.id, addMessage, setSocketStatus]);

  const publishMessage = useCallback((text, attachments = []) => {
    const socket = socketRef.current;
    if (!socket || socket.readyState !== WebSocket.OPEN) return false;

    let payload;
    try {
      payload = typeof text === 'string' ? JSON.parse(text) : text;
    } catch {
      payload = { type: 'chat', content: text };
    }
    if (!payload || typeof payload !== 'object' || Array.isArray(payload)) {
      payload = { type: 'chat', content: String(text) };
    }

    if (payload.type === 'chat' || !payload.type) {
      payload = {
        ...payload,
        type: 'chat',
        content: payload.content || payload.text || '',
        media: payload.media || attachments.map((attachment) => attachment.url || attachment.preview)[0] || '',
      };
    }
    try {
      socket.send(JSON.stringify(payload));
      return true;
    } catch (error) {
      console.error('Could not send a direct chat message:', error);
      return false;
    }
  }, []);

  const publishTyping = useCallback((isTyping) => {
    const socket = socketRef.current;
    if (socket?.readyState === WebSocket.OPEN) {
      socket.send(JSON.stringify({ type: isTyping ? 'typing' : 'stop_typing' }));
    }
  }, []);

  return { publishMessage, publishTyping, isConnected };
};