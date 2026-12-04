# WeChatPadPro 861 发行程序静态协议分析

日期：2026-09-09。目标：判断能否借鉴其 Pad 会话实现，解决 Webox 的 Linux 微信占用日常 PC 登录位置的问题。分析对象是项目公开发行包，不是用户微信数据。

**结论：这个发行程序具有可分析的实际协议代码，值得作为技术参考。已经确认独立的 iPad 设备配置分支、MMTLS 传输实现、Protobuf 编解码以及同步/发送相关数据结构。尚未验证三端共存，也没有恢复出可独立登录的协议客户端。**

## 样本与方法

- [GitHub Release v2.01](https://github.com/WeChatPadPro/WeChatPadPro/releases/tag/v2.01)，公开发布时间 2025-08-22。
- [下载附件](https://github.com/WeChatPadPro/WeChatPadPro/releases/download/v2.01/wechatpadpro_vios18.61-861_20250822_linux-amd64.zip)：23,976,531 字节。
- ZIP SHA-256：`9367619f6c882f691172c44acfab59581571c9c37b9f6e01db0138b2793bd048`，与 GitHub API 返回 digest 一致。
- 主程序：`wechatpadpro-linux-amd64-vios18.61-861`，35,282,759 字节。
- 主程序 SHA-256：`3af46a902830de49c040eeb8d910de89ba3d27a81fd6724f1cbf48adea9a7e0b`。
- ELF x86-64，静态链接，未剥离符号，保留 DWARF；Go 1.24.6，`CGO_ENABLED=0`，内部模块路径 `xiawan/wx`。

下载包、提取工具、符号表、结构体信息、选定函数反汇编、Protobuf 描述和 Swagger 均保存在 [分析目录](/Users/fish/Downloads/wechatpadpro-analysis-v2.01)。主程序按不可执行文件保存；整个分析过程没有执行发行程序或附带脚本，没有登录微信，没有联系二进制中出现的业务/授权服务。

方法：`file`、`go version -m`、Go 标准库 `debug/elf` / `debug/gosym` / `debug/dwarf`、`go tool objdump`。自写 Python 工具从文件字节中解压 gzip 内嵌描述符并解析 Protobuf descriptor 字段。共恢复 31,497 条函数记录、30 份 `.proto` 文件描述、488 个顶层消息描述。数量不代表所有代码都已审计；描述符 JSON 未完整导出 enum、options 等元数据，也不等于原始源码。

报告地址均为该 ELF 的虚拟地址，文件偏移另行明确标注。反汇编标出的 `.go:行号` 来自调试信息，**不表示已经取得对应 Go 源文件**。

## 1. iPad 分支具体改变了什么

发行包 Swagger 明确区分 `/login/GetLoginQrCodePad`、`GetLoginQrCodeAndroidPad`、`GetLoginQrCodeWin`、`GetLoginQrCodeMac`、`GetLoginQrCodeCar` 和 `GetLoginQrCodeWinUnified`。Pad 请求模型只有 `Check` 与 `Proxy`，没有对外公开的“强制三端共存”开关。[E1]

反汇编进一步确认：`GetLoginQrCodePad.GetLoginQrCodePadService.func1`（入口 `0xd5b160`）执行以下操作：[E2][E3]

| 操作 | 静态证据 |
| --- | --- |
| 临时设置默认平台为 `ipad` | `0xd5b1eb` 加载字符串地址，长度 4；`0xd5b1f7` 调用 `SetDefaultPlatform`，末尾有恢复默认平台的 defer |
| 将设备名设为 `iPad` | 字符串从 `0x10d8027` 取 4 字节，写入 `DeviceInfo` 的 `0x48` 字段；DWARF 将该偏移标为 `DeviceName` |
| 将品牌设为 `Apple` | 字符串地址 `0x10d8b3d`、长度 5，写入 `DeviceInfo.DeviceBrand`（`0x78`） |
| 设置设备系统信息 | 读取 `DeviceTypeIos` 写入 `DeviceInfo.OsType`；读取 `IPadOsVersion` 写入 `IphoneVer` |
| 为账号保存平台偏好 | `0xd5b494` 将 `ipad` 写入 `UserInfo.PreferredPlatform`（`0x230`） |
| 设置传输 User-Agent | `0xd5b4ad` 调用 `BuildPlatformUA`，结果写入 `MMInfo.UserAgent` |

Windows 分支也有对应的平台/设备修改，例如 `0xd5cc77` 调用 `SetDefaultPlatform` 时使用 `windows`。`GetBaseRequest` 根据平台分支选择 `WindowsClientVersion`、`MacClientVersion`、`CarClientVersion`、`WinUnifiedClientVersion` 等版本变量。[E2][E5]

这比“函数名叫 Pad”更强：**它实际构造了不同的设备和平台状态。** 但这仍不等于服务器一定将它认作可与日常 PC 共存的平板。`ExtDevLoginType` 等字段的存在，也不能直接解释成开启共存的位；本次没有完成这些字段的赋值、服务端含义与当前兼容性验证。

对 Webox 的含义：该项目走的是另建一个设备会话的路线。现有证据不支持通过改 Linux 微信窗口标题或简单 UA 配置就将其变成 Pad。独立实现应把设备配置与账号会话关联；不宜直接照搬临时修改全局默认平台的设计。后者的并发隔离是否可靠，还需要检查上层锁与调用约束，当前不作缺陷定论。

## 2. 已确认的协议分层

```mermaid
flowchart TD
    API[HTTP API / 控制器] --> Account[账号会话与设备配置]
    Account --> Request[业务请求对象]
    Request --> PB[Protobuf 编码]
    PB --> Pack[业务封包 Pack：包头与按模式编码]
    Pack --> MMTLS[MMTLS：握手与加密记录]
    MMTLS --> HTTP[短连接 HTTP]
    MMTLS --> TCP[长连接 TCP]
```

这是经所选函数确认的分层，不表示所有业务都走同一条路径。媒体还存在单独的 CDN 请求构造模块，例如 `cdnprotocol.go` 的上传与下载函数。[E4][E5][E6]

以 `SendLoginQRCodeRequest` 为例，入口 `0xb1e000`：[E4]

1. 创建二维码请求对象，调用 `GetBaseRequest`。
2. `0xb1e1ae` 调用 `github.com/golang/protobuf/proto.Marshal`。
3. `0xb1e1cc` 调用 `clientsdk.Pack`。
4. `0xb1e1f5` 调用 `mmtls.MMHTTPPostData`；关联业务 CGI 字符串为 `/cgi-bin/micromsg-bin/getloginqrcode`，长度 36。
5. 返回后调用 `DecodePackHeader`。

这里的 CGI 是传给内部传输函数的业务路径，不应不经检查就当成网络最外层 HTTP URL。它也与调用者访问的 `/login/GetLoginQrCodePad` 是不同层次。

`SendNewSyncRequest` 与 `SendTextMsg` 同样可见 `proto.Marshal → Pack → MMHTTPPostData → DecodePackHeader` 的直接调用序列，说明程序并非只有 API 外壳。[E4][E7]

`Pack` 本身存在 RSA、Hybrid、压缩后 AES 等分支。不能把它简化成“所有业务内容统一做一次 AES-GCM”：MMTLS 记录层加密和业务包的编码模式是两个层次；哪些请求选择哪些分支，需要逐项追踪。[E4]

## 3. MMTLS 不再只是名字线索

现在可以把先前文档研究中“无法证实 MMTLS”的判断推进为“已找到本样本的实现与直接调用证据”。[E6]

| 模块 | 已观察到的函数与行为 |
| --- | --- |
| 短连接握手 | `MMHandShakeByShortLink`（`0xa06240`）调用 `CreateHandShakeClientHelloData`、`CreateRecordData`、`MMHTTPPost`、响应解析与 `DealHandShakePackItems` |
| 长连接握手 | `MMHandShakeByLongLink`（`0xa04e20`）经 `MMTCPSendData` / `MMTCPRecvItems` 交换记录并处理握手 |
| 加密 | `AesGcmEncrypt`（`0x9fe800`）实际调用 Go 的 `crypto/aes.NewCipher` 与 `crypto/cipher.NewGCM` |
| 密钥派生 | `MMHTTPPackData`（`0xa08da0`）实际调用 `Sha256`、`HkdfExpand`、`EncryptedReqData`；`HkdfExpand` 中调用 `crypto/hmac.New` |
| 长连接封包 | `MMLongPackData`（`0xa05400`）调用长连接包头序列化与 `AesGcmEncrypt` |
| 密钥交换与会话续用 | 有 `CreateClientEcdhKeys`、`ServerHelloDeSerialize`、`NewSessionTicketDeSerialize`、PSK 序列化/处理等函数；不是只存在标准库依赖名 |

`MMInfo` 的调试类型也包含 `ShortHost`、`LongHost`、`LONGClientSeq`、`LONGServerSeq`、`ShortPskList`、`ClientEcdhKeys`、`LongHdkfKey`、TCP Conn 和 HTTP Client，与分层判断相符。[E3]

**未完成的部分：**握手完整状态机、随机数生成质量、证书验证完整性、全部密钥派生参数、nonce/序号规则和线上兼容性。这里没有声称实现符合标准 TLS；也没有仅凭函数名确定曲线或全部密码套件。

## 4. 恢复出的消息结构与可借鉴部分

`wechat.proto` 描述符位于主程序文件偏移 `0x168d580`。运行时 `BaseRequest.Descriptor` 与 `LoginQRCodeRequest.Descriptor` 都引用同一 `fileDescriptor_e74b134486e7456c` 符号，返回的类型索引分别为 8 与 15，对应提取描述中的类型。下表是描述符中实际存在的字段。[E8]

| 消息 | 字段示例 | 工程含义与边界 |
| --- | --- | --- |
| `BaseRequest` | `session_key`、`uin`、`device_id`、`client_version`、`os_type`、`scene` | 业务请求关联会话和设备；不能仅凭设备名切换完整身份 |
| `LoginQRCodeRequest` | `base_request`、`aes`、`opcode`、`device_name`、`ext_dev_login_type`、`hardware_extra`、`soft_type` | 二维码登录包含多组设备/登录信息；字段存在不证明每次都会填充 |
| `NewSyncRequest` | `oplog`、`selector`、`keyBuf`、`scene`、`deviceType`、`syncMsgDigest` | 存在协议自己的同步状态载体 |
| `NewSyncResponse` | `ret`、`cmdList`、`continueFlag`、`keyBuf`、`status`、`onlineVersion`、`svrTime` | 协议同步包含命令列表与后续同步状态；不是只推送一条文本 |
| `NewSendMsgRequest` | `msg_count`、`chat_send_list` | 发送有批量请求结构 |
| `MicroMsgRequestNew` | `toUserName`、`content`、`type`、`createTime`、`clientMsgId`、`msgSource`、`ctrlBit` | 协议层有客户端消息标识；并不证明公开 HTTP API 允许调用者传入或保证幂等 |
| `MicroMsgResponseNew` | `ret`、`msgId`、`clientMsgId`、`newMsgId`、`createTime`、`serverTime` 等 | 有协议返回码及消息标识，可作为发送结果关联的研究入口；不等同对方已读或终端已接收 |

字段编号也可恢复，例如 `NewSyncRequest.keyBuf=3`、`NewSyncResponse.keyBuf=4`、`continueFlag=3`、`MicroMsgResponseNew.newMsgId=8`。这些是本样本内嵌描述信息，不是腾讯官方规范。

重要限制：`BaseRequest` 的 DWARF 结构同时出现 `DeviceID` / `DeviceId`、`OsType` / `DeviceType`，与描述符的六字段列表并不一一对应。这可能来自兼容性别名或手工修改，具体原因未确认。正式重建编码器前必须继续核对 Go struct tags 和实际 Marshal 行为，不能直接把 JSON 转成 `.proto` 后就认为协议已复原。[E3][E8]

账号状态结构 `UserInfo` 明确区分 `Session`、`SessionKey`、`AutoAuthKey`、`SyncKey`、`FavSyncKey`、`SnsSyncKey`、`DeviceInfo`、`MMInfo` 和 `PreferredPlatform`。这支持在自己的实现中将身份、认证、传输状态、不同业务同步进度分开建模。[E3]

## 5. 对“三端共存 + AI 按需触发”的判断

**静态证据支持继续做 Pad 会话原型研究，但不支持现在就宣布问题已经解决。** 需要微信服务端实际接受该设备身份，并在 PC 登录/重启、Pad 掉线重连后仍允许共存。

若借鉴后自行实现，推荐边界如下：

1. **Pad 会话适配器：**负责设备配置、扫码授权、认证、心跳、同步与媒体通信。先验证和日常 PC 不互踢，再补齐更多接口。
2. **消息摄取与回放：**保留上游同步状态；将已接收事件可靠落盘，供 Webox 消费端按自己的游标重读。上游 `SyncKey` 与下游消费 cursor 不应直接混用。
3. **发送结果关联：**分别记录调用方请求 ID、协议客户端消息 ID、上游返回消息 ID 与结果。先验证重试和超时语义，再决定哪些失败可自动重发。
4. **AI 触发策略：**在会话层之外运行。Pad 可以持续同步，只有匹配规则的新消息才触发 AI；另行处理历史回放、自己发出的消息和 PC 上人工回复，避免循环或重复回复。

可以借鉴分层、数据模型和状态管理方式。独立兼容实现还需要协议测试样本、完整编码规则和真实互操作验证；本次未取得的源代码不能用反汇编函数名补写成“已还原源码”。原产品的付费授权和管理 API 也不属于微信协议本身，无需把这些产品机制移植进 Webox。

## 6. 相比首次仓库分析，需要修正的认识

- 当前 Git 仓库缺失核心源码，依然成立；**但公开发行程序保留了足够多的分析元数据，不能再说只能读使用文档。**
- 仓库里的 Swagger 引用缺失、线上地址 404，依然是本次观察；**发行 ZIP 附带了 `swagger.json` / `swagger.yml`。**
- 首次针对仓库 Compose 的 Redis/端口问题，不能套用到本 ZIP 的 README：后者示例配置了 Redis 密码，且未发布 MySQL/Redis 的宿主端口。
- 构建依赖中有 `github.com/mark3labs/mcp-go v0.29.0`。这补充了 MCP 技术线索，但本次未审查 MCP 工具注册与实际行为，仍不能承诺其集成能力。
- 公开样本是 2025 年的 861，而 README 宣传后续版本。所有函数地址、结构体和兼容性判断仅针对上述 SHA-256 的样本。

## 证据文件

- E1：[发行包 Swagger](/Users/fish/Downloads/wechatpadpro-analysis-v2.01/extracted/static/swagger/swagger.json)，按 `paths`、`definitions` 定位；[独立核对笔记](/Users/fish/Downloads/wechatpadpro-analysis-v2.01/api-findings.md)。
- E2：[登录分支反汇编](/Users/fish/Downloads/wechatpadpro-analysis-v2.01/login.asm)。字符串注释版 `login.asm.annotated` 会显示目标地址起的最多 100 字节，含相邻字符串，必须用机器指令中的字符串长度截取，不能全段当作一个值。
- E3：[DWARF 类型与字段偏移](/Users/fish/Downloads/wechatpadpro-analysis-v2.01/types.txt)。这些是内存结构偏移，不是线上报文偏移。
- E4：[业务请求与 Pack 反汇编](/Users/fish/Downloads/wechatpadpro-analysis-v2.01/business.asm)。
- E5：[基础请求与网络函数反汇编](/Users/fish/Downloads/wechatpadpro-analysis-v2.01/network.asm)。
- E6：[选定 MMTLS 函数反汇编](/Users/fish/Downloads/wechatpadpro-analysis-v2.01/transport.asm)。
- E7：[发送与同步处理反汇编](/Users/fish/Downloads/wechatpadpro-analysis-v2.01/messages.asm)。
- E8：[提取的 Protobuf 描述](/Users/fish/Downloads/wechatpadpro-analysis-v2.01/protobuf-descriptors.json)及[提取工具](/Users/fish/Downloads/wechatpadpro-analysis-v2.01/extract_descriptors.py)。
- E9：[全部函数记录](/Users/fish/Downloads/wechatpadpro-analysis-v2.01/functions.tsv)、[构建信息](/Users/fish/Downloads/wechatpadpro-analysis-v2.01/build-info.txt)。
