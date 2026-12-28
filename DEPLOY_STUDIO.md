# ProxyDeployment — 3x-ui Deploy Studio 定制版

基于 [MHSanaei/3x-ui](https://github.com/MHSanaei/3x-ui)（v3）二次开发，面向**多地区 VPS 极速部署、协议引导式配置、链接参数定制导出、多客户端节点组订阅生成以及本地/远程统一控制双模式**。

## 核心增强特性

1. **任意新 VPS 一键部署（[scripts/bootstrap.sh](scripts/bootstrap.sh)）**
   - 自动识别系统架构（`amd64` / `arm64` / `armv7`）、公网 IPv4/IPv6 与 GeoIP 地区，自动应用 BBR + QUIC/UDP 内核调优与防火墙放行。
   - 默认自动从本仓库 GitHub Releases 拉取已内嵌 Deploy Studio 前端的静态成品包。
   - 支持 **Local 本地独立管理**、**Master 中央主控**、**Agent 无头远程受控**三种模式（`XUI_DEPLOY_MODE`）。
2. **协议引导式部署向导（Web `/panel/deploy`）**
   - 内置 7 大主流协议分步向导：`vless-reality`、`vless-tls`（XHTTP/WS/gRPC）、`hysteria2`、`tuic`（v5）、`trojan-tls`、`shadowsocks-2022`、`amneziawg`。
   - **免 Cloudflare 强依赖**：支持免域名开箱即用（REALITY / SS-2022 / AmneziaWG / Hysteria2&TUIC 自动自签证书）以及任意手工 A 记录域名的 DNS 预检与 TLS 配置。
3. **协议链接导出与参数定制**
   - 支持保存多套 `ExportProfile` 预设（如 CF 优选 IP、中转入口、直连默认），实时覆写地址、端口、SNI、Host、Path、uTLS 指纹、ALPN、Flow 与变量备注模板（`{{flag}} {{region}} | {{protocol}} | {{remark}}`）。
4. **多客户端节点组订阅生成 & 可移植配置包**
   - 聚合本机与跨地区远程节点，自动生成地区分组、测速组（`url-test`）、故障转移组（`fallback`）与分流规则。
   - 原生输出 **Clash / Mihomo YAML**、**sing-box JSON**、**Shadowrocket / Surge INI**、**v2rayN Base64** 与明文 URI；公开订阅地址 `/deploy/sub/<token>` 支持按 `User-Agent` 自动识别客户端。
   - 支持 **Portable Bundle** 一键导出/导入，换 VPS 快速迁移全部预设、蓝图与订阅方案。
5. **双模式远程统一配置下发（Web Master + CLI `deployctl`）**
   - Agent 模式下自动隐藏 Web 登录页和 SPA（返回 `404`），仅保留 mTLS / Scoped API 控制面。
   - 提供跨平台零 CGO 命令行终端 [cmd/deployctl](cmd/deployctl/main.go)，支持声明式批量下发（参考 [deploy/fleet-example.yaml](deploy/fleet-example.yaml)）。

---

## 快速上手

### 1. 全新 Linux VPS 一键部署（本地独立模式 + 立即部署 VLESS REALITY）

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/danielhelloworld/ProxyDeployment/main/scripts/bootstrap.sh) \
  --mode local --region auto --protocol vless-reality
```

### 2. 新 VPS 以远程受控 Agent 模式一键接入 Master 主控

先在 Master 面板 `/panel/deploy` → **多地区集群与移植** 签发一次性接入令牌，然后在新 VPS 执行自动生成的命令：

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/danielhelloworld/ProxyDeployment/main/scripts/bootstrap.sh) \
  --mode agent --master https://master.example.com:2053 --join-token xui_join_xxx --region JP
```

### 3. 本地电脑通过 `deployctl` 统一远程配置下发与订阅生成

从 [Releases](https://github.com/danielhelloworld/ProxyDeployment/releases) 下载对应系统的 `deployctl` 二进制后：

```bash
# 声明式同步地区元数据、导出预设、订阅方案与部署蓝图
deployctl --url https://master.example.com:2053 --token <API_TOKEN> apply -f deploy/fleet-example.yaml

# 远程一键部署协议
deployctl --url https://master.example.com:2053 --token <API_TOKEN> deploy --protocol vless-reality --region JP

# 生成多客户端节点组订阅文件
deployctl --url https://master.example.com:2053 --token <API_TOKEN> build-sub --target mihomo -o clash.yaml
deployctl --url https://master.example.com:2053 --token <API_TOKEN> build-sub --target singbox -o sing-box.json

# 导出并覆写链接入口参数
deployctl --url https://master.example.com:2053 --token <API_TOKEN> export-links --override-addr 104.16.132.229 --override-port 443
```
