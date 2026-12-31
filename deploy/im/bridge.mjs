import { createInterface } from 'node:readline';
import { normalize, dingURL } from './events.mjs';
import { randomUUID } from 'node:crypto';

// stdout is reserved for structured events. SDK logs must never carry secrets into the host log.
for (const k of ['debug', 'info', 'warn', 'log', 'error']) console[k] = () => {};
const send = (obj) => process.stdout.write(JSON.stringify(obj) + '\n');
const pending = new Map();
const ready = () => send({ status: 'connected' });
const down = () => send({ status: 'reconnecting' });
const inbound = (c, raw, reply, ack) => {
  try {
    const msg = normalize(c, raw);
    if (!msg) {
      ack?.();
      return;
    }
    if (pending.size >= 64) return;
    const key = randomUUID();
    pending.set(key, { reply, ack });
    setTimeout(() => pending.delete(key), 660000).unref();
    send({ key, msg });
  } catch {
    send({ status: 'invalid_event' });
  }
};
async function start(c) {
  if (c.channel === 'feishu') {
    const lark = await import('@larksuiteoapi/node-sdk');
    const opts = { appId: c.app, appSecret: c.secret, loggerLevel: lark.LoggerLevel.error };
    const client = new lark.Client(opts);
    const info = await client.request({ url: '/open-apis/bot/v3/info', method: 'GET' });
    if (!info.bot?.open_id) throw Error('unknown bot');
    c.bot = info.bot.open_id;
    const ws = new lark.WSClient({ ...opts, onReady: ready, onReconnected: ready, onReconnecting: down });
    await ws.start({
      eventDispatcher: new lark.EventDispatcher({}).register({
        'im.message.receive_v1': async (event) =>
          inbound(c, event, async (text) => {
            const res = await client.im.v1.message.reply({
              path: { message_id: event.message.message_id },
              data: { msg_type: 'text', content: JSON.stringify({ text }) },
            });
            if (res.code !== 0) throw Error('reply failed');
          }),
      }),
    });
  } else if (c.channel === 'dingtalk') {
    const { DWClient, TOPIC_ROBOT } = await import('dingtalk-stream');
    const client = new DWClient({ clientId: c.app, clientSecret: c.secret, keepAlive: true });
    client.registerCallbackListener(TOPIC_ROBOT, (frame) => {
      const event = JSON.parse(frame.data);
      inbound(
        c,
        event,
        async (text) => {
          const res = await fetch(dingURL(event.sessionWebhook), {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            redirect: 'error',
            signal: AbortSignal.timeout(10000),
            body: JSON.stringify({ msgtype: 'text', text: { content: text } }),
          });
          if (!res.ok || (await res.json()).errcode !== 0) throw Error('reply failed');
        },
        () => client.socketCallBackResponse(frame.headers.messageId, {}),
      );
    });
    await client.connect();
    client.connected ? ready() : down();
    let connected = client.connected;
    setInterval(() => {
      if (client.connected !== connected) {
        connected = client.connected;
        connected ? ready() : down();
      }
    }, 5000);
  } else if (c.channel === 'wecom') {
    const { WSClient } = await import('@wecom/aibot-node-sdk');
    const ws = new WSClient({ botId: c.app, secret: c.secret });
    ws.on('authenticated', ready);
    ws.on('disconnected', down);
    ws.on('error', down);
    ws.on('message.text', (frame) =>
      inbound(c, frame.body, (text) => ws.replyStream(frame, randomUUID(), text, true)),
    );
    ws.connect();
  } else process.exit(1);
}
let initialized = false;
const lines = createInterface({ input: process.stdin });
lines.on('close', () => process.exit(0));
lines.on('line', async (line) => {
  try {
    const body = JSON.parse(line);
    if (!initialized) {
      initialized = true;
      try {
        await start(body);
      } catch {
        process.exit(1);
      }
      return;
    }
    const request = pending.get(body.key);
    if (!request) return;
    if (body.accepted) {
      request.ack?.();
      request.ack = null;
      return;
    }
    pending.delete(body.key);
    request.ack?.();
    if (body.text) {
      await request.reply(body.text);
      ready();
    }
  } catch {
    send({ status: 'delivery_error' });
  }
});
