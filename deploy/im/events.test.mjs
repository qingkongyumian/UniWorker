import test from 'node:test';
import assert from 'node:assert/strict';
import { normalize, dingURL } from './events.mjs';
test('Feishu tenant and bot mention', () => {
  const c = { channel: 'feishu', bot: 'bot', tenant: 'corp' };
  const e = {
    message: {
      message_id: 'm',
      chat_id: 'chat',
      message_type: 'text',
      content: '{"text":"@xx task"}',
      chat_type: 'group',
    },
    sender: { sender_type: 'user', tenant_key: 'corp', sender_id: { open_id: 'u' } },
  };
  assert.equal(normalize(c, e), undefined);
  e.message.mentions = [{ key: '@xx', id: { open_id: 'bot' } }];
  assert.equal(normalize(c, e).text, 'task');
  assert.equal(normalize({ ...c, tenant: 'external' }, e), undefined);
});
test('DingTalk trust boundaries', () => {
  const e = {
    senderCorpId: 'corp',
    chatbotCorpId: 'corp',
    msgtype: 'text',
    conversationId: 'c',
    conversationType: '1',
    senderStaffId: 'u',
    msgId: 'm',
    text: { content: 'ok' },
  };
  assert.equal(normalize({ channel: 'dingtalk', tenant: 'corp' }, e).chatType, 'p2p');
  assert.equal(normalize({ channel: 'dingtalk', tenant: 'other' }, e), undefined);
  assert.throws(() => dingURL('https://example.org/robot/sendBySession'));
  assert.equal(dingURL('https://oapi.dingtalk.com/robot/sendBySession?session=test').protocol, 'https:');
});
test('WeCom binds sender to bot', () => {
  const c = { channel: 'wecom', app: 'bot' };
  const e = {
    aibotid: 'bot',
    msgtype: 'text',
    msgid: 'id',
    chattype: 'single',
    text: { content: 'hello' },
    from: { userid: 'u' },
  };
  assert.equal(normalize(c, e).chatId, 'u');
  assert.equal(normalize(c, { ...e, chattype: 'group' }), undefined);
  assert.equal(normalize(c, { ...e, aibotid: 'other' }), undefined);
});
