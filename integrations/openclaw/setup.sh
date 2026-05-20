#!/usr/bin/env bash
# 安装 OpenClaw + 微信插件（ClawBot），并确保使用 ~/.openclaw 自带的 Node 22。
set -euo pipefail

export PATH="${HOME}/.openclaw/bin:${PATH}"

if ! command -v openclaw >/dev/null 2>&1; then
  echo ">>> 安装 OpenClaw（含 Node 22 用户态环境）..."
  curl -fsSL https://openclaw.ai/install-cli.sh | bash -s -- --no-onboard
  export PATH="${HOME}/.openclaw/bin:${PATH}"
fi

echo ">>> OpenClaw: $(openclaw --version)"
echo ">>> Node (bundled): $(${HOME}/.openclaw/tools/node/bin/node -v)"

echo ">>> 安装微信插件..."
npx -y @tencent-weixin/openclaw-weixin-cli install

echo ""
echo "完成。请将以下内容加入 ~/.zshrc："
echo '  export PATH="$HOME/.openclaw/bin:$PATH"'
echo ""
echo "然后："
echo "  1. export STOCK_AGENT_API_TOKEN=你的令牌"
echo "  2. 在本仓库启动: ./bin/stockagent -config configs/config.yaml"
echo "  3. openclaw gateway restart"
