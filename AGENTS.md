# simpleserver 开发流程

新功能按下面顺序走。**某一步失败或用户不满意，退回上一步改，不要跳步往前冲。**

## 1. 改代码

在本地仓库改 Go 代码、`public/` 页面和配置示例。以本地工作区为唯一真相。

## 2. 编译和单测

**都在 instabox 的 `ib` 上跑，本机不跑 `go build` / `go test`。**

一条命令同步代码、编译并跑单测：

```sh
tools/instabox-build.sh
```

额外参数会传给 `go test`（例如 `tools/instabox-build.sh -run LLM -v`）。
只允许用现有的盒子 `ib`，**不要自行 `instabox create` / `instabox fork` 新机器**：
新增 / 重建机器必须先得到用户明确同意。

细节（盒子规格、同步原理、手动命令、依赖下载）见 [`INSTABOX.md`](INSTABOX.md)。
编译完不用就 `instabox suspend ib`（之后要先 `instabox start ib`）。

失败时看脚本输出，回到第 1 步改代码，不要为了「跑通」在盒子上直接改代码
（盒子每次都会被 `git reset --hard` 覆盖）。

## 3. 部署

部署脚本在服务器上 `git pull --ff-only` 并编译，所以先把改动提交并推送到
`origin/main`，再在本地跑：

```sh
./deploy_all.sh arm      # 单台
./deploy_all.sh all      # arm → ddeb → ats → hka → lse → lss → lsu
```

本机只直连 arm 和 ddeb，其余机器都经 ddeb 二跳。

## 4. 验证

```sh
./deploy_all.sh verify   # 对比各机 /healthz 的 vcs_revision 与本地 HEAD
```

或直接 `curl https://<domain>/healthz`。部署脚本会在成功后自动校验一次。

## 5. 推送代码

验证通过后再提交。不要提交 `config.json`（本地真实配置，已 gitignore）、
`simpleserver` 二进制和任何 key。**任何情况下不要自行打 tag 或修改版本号。**
