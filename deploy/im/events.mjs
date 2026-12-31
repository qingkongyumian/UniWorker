// Normalize only provider-authenticated text messages. Never forward vendor tokens.
export function normalize(c, event) {
  let msg,
    sender,
    chat,
    type,
    text,
    mentioned = false;
  if (c.channel === 'feishu') {
    const m = event.message,
      u = event.sender;
    if (u?.sender_type !== 'user' || m?.message_type !== 'text' || u.tenant_key !== c.tenant) return;
    msg = m.message_id;
    sender = u.sender_id.open_id;
    chat = m.chat_id;
    type = m.chat_type;
    text = JSON.parse(m.content).text;
    for (const mention of m.mentions || []) {
      if (c.bot && mention.id?.open_id === c.bot) {
        mentioned = true;
        text = text.replace(mention.key, '');
      }
    }
  } else if (c.channel === 'dingtalk') {
    if (event.msgtype !== 'text' || event.senderCorpId !== c.tenant || event.chatbotCorpId !== c.tenant)
      return;
    msg = event.msgId;
    sender = event.senderStaffId;
    chat = event.conversationId;
    type = { 1: 'p2p', 2: 'group' }[event.conversationType];
    text = event.text?.content;
    mentioned = event.isInAtList === true;
  } else if (c.channel === 'wecom') {
    if (event.aibotid !== c.app || event.msgtype !== 'text') return;
    msg = event.msgid;
    sender = event.from?.userid;
    chat = event.chatid || sender;
    type = event.chattype === 'single' ? 'p2p' : event.chattype;
    text = event.text?.content;
    // Group handling requires an explicit mention. Ignore ambiguous callbacks.
    mentioned = !!c.bot && text?.startsWith('@' + c.bot + ' ');
    if (mentioned) text = text.slice(c.bot.length + 2);
  }
  if (!['p2p', 'group'].includes(type) || (type === 'group' && !mentioned)) return;
  if (![msg, sender, chat, text].every((x) => typeof x === 'string' && x.trim()) || text.length > 8000)
    return;
  return {
    externalMsgId: msg,
    externalUserId: sender,
    chatId: chat,
    chatType: type,
    mentionedBot: mentioned,
    text: text.trim(),
  };
}

export function dingURL(raw) {
  const url = new URL(raw);
  if (
    url.origin !== 'https://oapi.dingtalk.com' ||
    url.username ||
    url.password ||
    url.pathname !== '/robot/sendBySession'
  )
    throw Error('unexpected destination');
  return url;
}
