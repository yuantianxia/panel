# CNB 构建环境镜像：golang:1.26.11 + 预置 Node 22.23.5 + Go 模块缓存（“缓存跟着镜像走”）。
# 镜像源策略：仅 CNB 流水线构建时由 .cnb.yml 的 buildArgs 注入腾讯云内网镜像源；
# 不带参数构建（本地/其他环境）一律走官方默认源（nodejs.org / registry.npmjs.org / Go 默认 proxy.golang.org）。
# 由 .cnb.yml 的 docker.build.versionBy 以本文件 + go.mod + go.sum 内容计算镜像版本：
# 依赖不变则复用缓存镜像，仅在变更时重建；构建产物经 dockerfile:cache 共享仓库分发，
# 换构建节点也能复用模块缓存，不依赖节点本地卷（卷只保留编译缓存 go-build 与 npm 缓存）。
# 流水线因此不再需要 node-runtime 下载/校验/解包阶段。
FROM golang:1.26.11

# Node 固定版本及 SHA256；摘要来自 https://nodejs.org/dist/v22.23.5/SHASUMS256.txt（2026-12-03 核对）。
# nodejs-release 镜像站是 nodejs.org/dist 的字节级镜像，摘要一致；不符即失败。
# golang:1.26.11 镜像自带 curl/tar/git 但无 xz（实测 tar.xz 解包失败），故用 .tar.gz。
ARG NODE_VERSION=v22.23.5
# 镜像源构建参数：CNB 注入内网源；缺省=官方源。NPM_REGISTRY/GO_PROXY 为空即不设置（npm/Go 默认）。
ARG NODE_MIRROR=https://nodejs.org/dist
ARG NPM_REGISTRY=
ARG GO_PROXY=

RUN case "$(uname -m)" in \
      x86_64) NODE_ARCH=x64; NODE_SHA=c54118104acc524633b5abe106bbf44a53126ec8b4e5fa105cb92b5d7de8a1a1 ;; \
      aarch64) NODE_ARCH=arm64; NODE_SHA=8bd3dc69eee8f3f226315a80d7d1d4faccf217a4c8fae500168ac2e38f3bdba3 ;; \
      *) echo "unsupported architecture: $(uname -m)"; exit 1 ;; \
    esac \
 && curl --fail --silent --show-error --location --proto '=https' --proto-redir '=https' \
      "$NODE_MIRROR/$NODE_VERSION/node-$NODE_VERSION-linux-$NODE_ARCH.tar.gz" -o /tmp/node.tar.gz \
 && echo "$NODE_SHA  /tmp/node.tar.gz" | sha256sum -c - \
 && tar -xzf /tmp/node.tar.gz -C /usr/local --strip-components=1 \
 && rm /tmp/node.tar.gz \
 && if [ -n "$NPM_REGISTRY" ]; then npm config set registry "$NPM_REGISTRY" --location=global; fi \
 && node --version \
 && npm --version

# GOPROXY 置空等价于未设置，Go 取默认 proxy.golang.org,direct。
# 腾讯云 goproxy 灰度中（mirrors.tencent.com/go/ 或 mirrors.cloud.tencent.com/go/）：
# CNB 经 buildArgs 注入统一域名（VPC 内自动走内网）并串联 goproxy.cn 回退、direct 兜底；
# 该代理支持 sumdb 转发（/sumdb/sum.golang.org/supported → 200），冷启动校验无需直连 sum.golang.org。
# ENV 置于 go mod download 之前，模块下载直接走注入的代理。
ENV GOPROXY=${GO_PROXY}

# Go 模块缓存烘进镜像层（/go/pkg/mod）：by 仅放行 go.mod/go.sum 进构建上下文。
# 依赖不变则此层与镜像版本稳定，任何节点拉起镜像即有全量模块，go vet/test/build 零模块下载。
COPY go.mod go.sum /
RUN go mod download
