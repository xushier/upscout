import type { ChannelType } from "./types";

export const channelTypeLabels: Record<ChannelType, string> = {
  ntfy: "ntfy",
  gotify: "Gotify",
  webhook: "Webhook",
  wecom_app: "企业微信应用",
  wecom_bot: "企业微信机器人",
  telegram: "Telegram",
  dingtalk: "钉钉机器人",
  feishu: "飞书机器人",
  bark: "Bark",
  pushplus: "PushPlus",
  serverchan: "Server酱",
  smtp: "SMTP 邮件",
};

export const channelTypeDescriptions: Record<ChannelType, string> = {
  ntfy: "通过 ntfy 服务器推送手机通知",
  gotify: "自托管 Gotify 消息服务",
  webhook: "向任意 HTTP 接口发送 JSON 回调",
  wecom_app: "企业微信自建应用消息",
  wecom_bot: "企业微信群机器人 Webhook",
  telegram: "Telegram Bot 消息",
  dingtalk: "钉钉群机器人，支持加签校验",
  feishu: "飞书群机器人，支持签名校验",
  bark: "Bark 推送到 iPhone，支持自建服务器",
  pushplus: "PushPlus 微信消息推送",
  serverchan: "Server酱微信消息推送",
  smtp: "通过 SMTP 服务器发送邮件通知",
};
