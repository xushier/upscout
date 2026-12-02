import type { ChannelType } from "./types";

export const channelTypeLabels: Record<ChannelType, string> = {
  ntfy: "ntfy",
  gotify: "Gotify",
  webhook: "Webhook",
  wecom_app: "企业微信应用",
  wecom_bot: "企业微信机器人",
  telegram: "Telegram",
};

export const channelTypeDescriptions: Record<ChannelType, string> = {
  ntfy: "通过 ntfy 服务器推送手机通知",
  gotify: "自托管 Gotify 消息服务",
  webhook: "向任意 HTTP 接口发送 JSON 回调",
  wecom_app: "企业微信自建应用消息",
  wecom_bot: "企业微信群机器人 Webhook",
  telegram: "Telegram Bot 消息",
};
