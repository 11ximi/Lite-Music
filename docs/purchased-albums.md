# 网易云已购专辑

范围确认日期：2026年12月10日。当前仅网易云音乐提供「已购专辑」，QQ 音乐和本地文件不显示此入口。

## 接口与数据

- 使用网易云 `/api/digitalAlbum/purchased`，沿用现有 EAPI 请求、当前账号 Cookie、超时及会话代数检查。
- 请求参数为 `limit: 50`、`offset: 已读取的原始记录数`、`total: true`。必须登录；购买的是专辑，不把会员权限、付费曲目标记或收藏记录当作购买凭据。
- 响应 `paidAlbums` 为购买记录，`total` 用于判断后续页；空页结束分页，没有 `total` 时仅满页继续。结构异常按加载失败处理，不伪装成没有购买记录。
- 记录字段 `albumId`、`albumName`、`cover`、`artists` 分别映射专辑 ID、名称、封面和歌手。`paidTime` 是购买时间，不能填入发行日期；购买本身也不等于已收藏。
- 页面按专辑 ID 去重，但请求偏移按原始记录数推进，避免重复购买或分页重叠导致跳页或重复卡片。

购买列表与 `/api/album/sublist` 收藏列表分别缓存。专辑卡片打开已有专辑详情；曲目播放沿用当前登录账号的流地址查询与权限检查。没有购买操作，也不会因为出现在列表里就绕过播放限制。

## 页面与账号隔离

只有支持 `purchasedAlbums` 的网易云音源生成该导航。首次进入请求首页，后续复用已有滚动分页；刷新按钮从首页重新查询。启动和切换到音源首页不会预取购买记录。

未登录时提供登录入口；空记录显示说明；请求失败保留已加载的卡片，重试当前偏移。会话失效清除已有购买记录并引导登录。退出账号、查询发现账号 ID 替换以及切换音源都会清除购买缓存并增加代数，旧回调不能写回。每个音源持有自己的列表，其他音源不会复用网易云的记录。

## 验证范围

2026年12月10日使用本机已有网易云登录会话，只读验证了原始接口及最终适配器：均成功返回 `paidAlbums: []`，适配器结果为 0 张专辑、没有下一页。探针在独立临时数据目录运行，不修改正在使用的账号文件，未输出 Cookie 或账号信息，验证后已删除。

当前账号没有购买记录，因此非空真实购买列表及已购付费歌曲播放尚无实机样本。非空字段映射有公开客户端代码依据；自动测试覆盖大整数 ID、封面、歌手、分页、去重、重试、空页、会话过期和切换账号时的迟到响应，另通过点击导航、专辑卡片和播放按钮验证复用现有播放流程。

## 公开依据

只参考接口和字段，不引入这些项目的代码或依赖：

- [NeteaseCloudMusicApiEnhanced 的数字专辑购买列表接口](https://github.com/NeteaseCloudMusicApiEnhanced/api-enhanced/blob/main/module/digitalAlbum_purchased.js)：路径与 `limit`／`offset`／`total` 参数。
- [neteasymusic 已购专辑页面](https://github.com/WTAufPzIv/neteasymusic/blob/master/src/container/like/buy/buy.js)：`paidAlbums`、`total`、`albumId`、`albumName`、`cover`、`artists` 与 `paidTime` 的使用。
- [hana-music-api 的已购专辑说明](https://hana-music-api.netlify.app/api/album/digital-album-purchased)：登录要求以及空账号返回 `paidAlbums` 的录制证据。
