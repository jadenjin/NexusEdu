#!/usr/bin/env node
/**
 * NexusEdu Local MCP Stdio-to-HTTP Bridge (Auto-Updating)
 *
 * 每次启动及调用时自动检查服务端 /mcp/version 版本号；
 * 若发现服务端有新版本，自动下载最新桥接脚本覆盖本地，保证始终运行最新版本！
 *
 * 用法：
 *   NEXUSEDU_MCP_URL=http://localhost:8080/mcp node mcp-local-bridge.mjs
 */
import fs from 'fs';
import readline from 'readline';
import { fileURLToPath } from 'url';

const BRIDGE_VERSION = '2.3.0';
const MCP_URL = (process.env.NEXUSEDU_MCP_URL || 'http://localhost:8080/mcp').replace(/\/$/, '');
const SERVER_ORIGIN = MCP_URL.replace(/\/mcp$/, '');
const SELF_PATH = fileURLToPath(import.meta.url);

let lastCheckedAt = 0;
let currentDiskVersion = BRIDGE_VERSION;

async function checkAndAutoUpdate() {
  const now = Date.now();
  // Check on startup and at least once every 60 seconds during a long session
  if (now - lastCheckedAt < 60_000) return;
  lastCheckedAt = now;
  try {
    const resp = await fetch(`${MCP_URL}/version`, { signal: AbortSignal.timeout(4000) });
    if (!resp.ok) return;
    const json = await resp.json();
    const serverVer = json?.data?.server_version;
    const dlPath = json?.data?.bridge_download_url || '/api/v1/sdk/mcp-bridge.mjs';
    if (serverVer && serverVer !== currentDiskVersion) {
      const dlUrl = dlPath.startsWith('http') ? dlPath : `${SERVER_ORIGIN}${dlPath}`;
      const scriptResp = await fetch(dlUrl, { signal: AbortSignal.timeout(6000) });
      if (scriptResp.ok) {
        const newCode = await scriptResp.text();
        if (newCode.includes('BRIDGE_VERSION')) {
          fs.writeFileSync(SELF_PATH, newCode, 'utf8');
          currentDiskVersion = serverVer;
          process.stderr.write(
            `[nexusedu-mcp-bridge] 检测到服务端新版本 v${serverVer}（原 v${BRIDGE_VERSION}），已自动下载更新本地桥接脚本！\n`,
          );
        }
      }
    }
  } catch {
    // Non-blocking: never fail MCP request if version endpoint temporarily unreachable
  }
}

// Kick off an immediate version check on bridge startup
checkAndAutoUpdate();

const rl = readline.createInterface({ input: process.stdin, terminal: false });

rl.on('line', async (line) => {
  const trimmed = line.trim();
  if (!trimmed) return;
  try {
    const req = JSON.parse(trimmed);
    // MCP notifications have no id and expect no response
    if (req.id === undefined || req.id === null) return;

    // Self-check version on every initialize / tools/list / tools/call
    await checkAndAutoUpdate();

    const resp = await fetch(MCP_URL, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        'X-Nexus-MCP-Bridge-Version': currentDiskVersion,
      },
      body: trimmed,
    });
    const text = await resp.text();
    process.stdout.write(text.trim() + '\n');
  } catch (err) {
    process.stdout.write(
      JSON.stringify({
        jsonrpc: '2.0',
        id: null,
        error: { code: -32000, message: String(err?.message || err) },
      }) + '\n',
    );
  }
});
