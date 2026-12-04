# INSTABOX

simpleserver 的编译和单测跑在 instabox 的 Linux 盒子上，本机只负责改代码。
**本机不跑 `go build` / `go test`**（也不为了图快临时跑一次），盒子上下载依赖、
编译、测试都在 `/data/workspace/simpleserver` 里完成。

**只用现有的 `ib`，不要自行 `instabox create` / `instabox fork` 新机器。**
`ib` 是共用编译机（`/data/workspace` 下还有 `lsh`、`agentping`、`pipilot`），
新增 / 重建机器必须先得到用户明确同意。

## 盒子

| 项 | 值 |
| --- | --- |
| 盒子 | `ib`（instabox free plan，4 vCPU / 8 GB，Debian 13） |
| 仓库 | `/data/workspace/simpleserver`（`/data` 是持久盘，HOME 是 `/data/home`） |
| 用户 | `user`，免密 sudo（不是本机用户名 `dilfish`） |
| Go | 1.27.1，`/usr/local/bin/go`（已满足 `go.mod` 的 `go 1.27`） |
| 模块缓存 | `/data/home/go/pkg/mod`（`/data` 持久盘，重启 / 挂起不丢） |
| GOPROXY | `https://proxy.golang.org,direct`（默认；下不动时见下面的「依赖下载」） |

盒子闲置 30 分钟自动挂起；`instabox exec` / `instabox ssh` 会自动唤醒。
单次运行上限 120 分钟（`maxRunMinutes`），到点强制挂起并冷却 10 分钟。
编译完不用就 `instabox suspend ib`，挂起的时间不计入运行时长。

**手动挂起的盒子不会自动唤醒**：`instabox suspend ib` 之后 `exec` / `ssh` 会报
`sandbox ib is paused; run instabox start ib`。脚本开头已经兜底 `instabox start ib`，
手动操作时要自己先 start。

## 日常：一条命令

```sh
tools/instabox-build.sh
```

它做四件事：

1. `git bundle` 把当前分支同步过去，并在盒子上 `git reset --hard`，所以本地
   删除 / 改名的文件在盒子上也会消失（盒子第一次没有仓库时会从 bundle
   `git clone`）；
2. 把未提交改动（tracked 的修改 + 未被 ignore 的未跟踪文件）打成 tar 铺到
   `/data/workspace/simpleserver`（不能用 `instabox push` 推目录：目标已存在时
   它会套一层 `simpleserver/simpleserver`）；
3. 盒子上的 `go build ./...`；
4. 盒子上的 `go test -count=1 ./...`。

额外参数会原样传给 `go test`，例如：

```sh
tools/instabox-build.sh -race        # 需要盒子上有 gcc；没有就报 CGO 错误
tools/instabox-build.sh -run LLM -v  # 只跑匹配的测试
```

`go build` 或 `go test` 失败时脚本以非 0 退出，不会继续往下跑。

耗时参考：首次（下依赖 + 编译）约 30–60 秒；改几个 `.go` 文件约 10–20 秒，
大部分是同步代码和 ssh 的开销。

## 手动命令

```sh
# 只同步（不构建）：把「当前工作区」推上去
BRANCH=$(git rev-parse --abbrev-ref HEAD)
git bundle create /tmp/simpleserver-sync.bundle "refs/heads/$BRANCH"
instabox cp /tmp/simpleserver-sync.bundle ib:/tmp/simpleserver-sync.bundle
instabox ssh ib -- "if [ -d /data/workspace/simpleserver/.git ]; then cd /data/workspace/simpleserver && git fetch -q -f /tmp/simpleserver-sync.bundle 'refs/heads/$BRANCH:refs/instabox/sync' && git reset -q --hard refs/instabox/sync; else mkdir -p /data/workspace && git clone -q -b $BRANCH /tmp/simpleserver-sync.bundle /data/workspace/simpleserver; fi"

# 未提交改动
{ git ls-files -z --cached --others --exclude-standard; } > /tmp/simpleserver-files.z
tar --no-xattrs --no-fflags -czf /tmp/simpleserver-src.tgz --null -T /tmp/simpleserver-files.z
instabox cp /tmp/simpleserver-src.tgz ib:/tmp/simpleserver-src.tgz
instabox ssh ib -- "cd /data/workspace/simpleserver && tar -xzf /tmp/simpleserver-src.tgz && rm -f /tmp/simpleserver-src.tgz"

# 本地删掉的 tracked 文件
git ls-files -z --deleted > /tmp/simpleserver-deleted.z
[ -s /tmp/simpleserver-deleted.z ] && instabox cp /tmp/simpleserver-deleted.z ib:/tmp/simpleserver-deleted.z && instabox ssh ib -- "cd /data/workspace/simpleserver && xargs -0 -r rm -f < /tmp/simpleserver-deleted.z; rm -f /tmp/simpleserver-deleted.z"

# 单独构建 / 单测 / 进盒子
instabox ssh ib -- 'cd /data/workspace/simpleserver && go build ./...'
instabox ssh ib -- 'cd /data/workspace/simpleserver && go test -count=1 ./...'
instabox ssh ib

# 看状态 / 挂起
instabox get ib
instabox suspend ib
```

- `instabox exec` 最多 600 秒，长任务用 `instabox ssh`（无时间限制）。
- 盒子里的 git 没有远端凭据，只能编译，`git push` / `git pull` 在盒子上会失败。

## 首次准备（在 `ib` 上做一次）

`ib` 已装好 Go 1.27.1，`/data/workspace/simpleserver` 不存在时脚本会自动从
bundle `git clone`，不需要手工建目录。第一次跑 `tools/instabox-build.sh` 会下载
模块依赖，之后走 `/data/home/go/pkg/mod` 缓存。

`ib` 是和其他项目（`lsh`、`agentping`、`pipilot`）共用的，**不要动它们的目录**；
simpleserver 只写 `/data/workspace/simpleserver`。

### 依赖下载

默认 `GOPROXY=https://proxy.golang.org,direct`。盒子访问官方代理失败时，在命令前
临时换源（不要改盒子的全局配置）：

```sh
GOPROXY=https://goproxy.cn,direct instabox ssh ib -- 'cd /data/workspace/simpleserver && go build ./...'
```

## 注意

- **编译和单测都只在盒子上跑，本机不要跑 `go build` / `go test`。**
  本机只负责改代码、同步、部署。
- **盒子是编译机，不要在盒子上改代码。** 脚本每次 `git reset --hard` + 推送，
  盒子上的改动会被覆盖。
- 代码以本地为唯一真相，盒子掉了不影响仓库。
- 本地无改动但盒子行为诡异时，先
  `instabox exec ib --cwd /data/workspace/simpleserver -- 'git status --porcelain'`
  对比；盒子上的残留未跟踪文件不会被自动清理（`git reset --hard` 只管已跟踪
  文件），需要时手动 `git clean -nd` 看一眼再清。
- 磁盘：`df -h /data` 看用量。`/data` 目前 20 GB，已用约 7 GB；Go 缓存只占
  几百 MB，够用。满了先清 `/data/home/go/pkg/mod/cache`，不要先扩容。
- 部署不经过盒子：服务器上 `deploy_all.sh` 自己 `git pull` 并 `go build`。
  instabox 只做本地的编译/单测验证。
