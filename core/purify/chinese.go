package purify

import (
	"cmp"
	"slices"
	"strings"
)

// Editorial defaults, in traditional/simplified pairs. Phrases disambiguate
// characters whose preferred spelling depends on context.
const pairs = `
書书 讀读 寫写 漢汉 語语 識识 詞词 話话 說说 詩诗 詠咏 評评 論论 譯译 計计
記记 訂订 認认 調调 試试 證证 課课 講讲 訊讯 該该 詢询 誌志 訴诉 謝谢 誠诚
設设 許许 請请 讓让 議议 詳详 誤误 謎谜 體体 轉转 換换 簡简 學学 術术 題题
節节 類类 頁页 標标 顯显 圖图 館馆 報报 紙纸 筆笔 畫画 閱阅 覽览 錄录 檔档
條条 總总 編编 輯辑 複复 製制 選选 開开 關关 鍵键 線线 網网 頻频 載载 點点
擊击 連连 結结 絡络 統统 組组 數数 據据 庫库 內内 價价 軟软 電电 腦脑 機机
頭头 風风 東东 車车 門门 馬马 鳥鸟 魚鱼 龍龙 鳳凤 貓猫 烏乌 雞鸡 葉叶 樹树
橋桥 樓楼 燈灯 鐘钟 錶表 見见 觀观 視视 聽听 聲声 樂乐 廣广 場场 陽阳 陰阴
雲云 藍蓝 綠绿 紅红 黃黄 顏颜 燦灿 雙双 飛飞 夢梦 遠远 歲岁 歷历 時时 間间
過过 遲迟 進进 來来 歸归 終终 從从 後后 這这 個个 麼么 們们 誰谁 裡里 為为
與与 對对 應应 還还 無无 於于 達达 會会 愛爱 國国 華华 臺台 灣湾 鄉乡 鄰邻
區区 縣县 園园 長长 張张 陳陈 劉刘 楊杨 趙赵 孫孙 吳吴 鄭郑 義义 親亲 媽妈
兒儿 億亿 萬万 幾几 兩两 歡欢 誕诞 產产 發发 現现 實实 處处 戰战 爭争 勝胜
軍军 難难 強强 務务 動动 勞劳 運运 變变 態态 規规 則则 準准 確确 給给 經经
濟济 資资 費费 錢钱 銀银 買买 賣卖 顧顾 懷怀 憶忆 慮虑 懶懒 傷伤 淚泪 滿满
盡尽 輕轻 隨随 隻只 帶带 壞坏 極极 興兴 氣气 雖虽 聯联 維维 約约 絕绝 繼继
續续 傳传 遞递 獲获 減减 漸渐 縮缩 優优 質质 淨净 雜杂 濃浓 潔洁 舊旧 劍剑
靈灵 俠侠 聖圣 貴贵 邊边 鐵铁 飲饮 飯饭 斷断 遊游 隱隐 驗验 環环 壓压 響响
領领 預预 備备 導导 將将 訪访 隊队 專专 適适 詡诩 飄飘 懸悬 錯错 尋寻 問问
離离 賽赛 劇剧 負负 眾众 輸输 歐欧 閉闭 縱纵 樣样 齊齐 錦锦 羅罗 寶宝 順顺
廳厅 較较 潛潜 訓训 項项 號号 師师 裝装 藝艺 敵敌 覺觉 帥帅 靜静 擁拥 殘残
聰聪 願愿 貝贝 啟启 團团 構构 護护 婦妇 遺遗 餘余 倉仓 測测 圓圆 韻韵 爺爷
閃闪 獨独 癡痴 業业 齒齿 鎮镇 湯汤 郵邮 購购 輪轮 賞赏 習习 綜综 擇择 飾饰
談谈 諧谐 閒闲 創创 贊赞 廠厂 貧贫 織织 權权 衛卫 細细 輝辉 戲戏 橫横 堅坚
驚惊 責责 麗丽 溫温 熱热 騎骑 滅灭 躍跃 屬属 緣缘 棧栈 侶侣 飽饱 燒烧 譜谱
髒脏 晝昼 濕湿 牆墙 單单 暢畅 種种 碼码 莊庄 鬥斗
皇后皇后 太后太后 王后王后 頭髮头发 理髮理发 髮型发型 白髮白发 發展发展 發現发现
乾淨干净 乾燥干燥 幹部干部 幹活干活 乾坤乾坤 公里公里 千里千里 裡面里面
複製复制 重複重复 複雜复杂 麵條面条 方便麵方便面 拉麵拉面 一隻一只 手錶手表
`

var traditional, simplified = dictionaries()
var t2s, s2t = build(traditional, nil), build(simplified, nil)

func dictionaries() (map[string]string, map[string]string) {
	t, s := map[string]string{}, map[string]string{}
	for _, pair := range strings.Fields(pairs) {
		chars := []rune(pair)
		half := len(chars) / 2
		a, b := string(chars[:half]), string(chars[half:])
		t[a], s[b] = b, a
	}
	t["裏"], t["髮"], t["乾"], t["幹"], t["復"], t["麵"], t["註"], t["週"] = "里", "发", "干", "干", "复", "面", "注", "周"
	s["只"], s["表"], s["制"], s["复"] = "只", "表", "制", "復"
	return t, s
}

func build(dict, overrides map[string]string) *strings.Replacer {
	// Put overrides first, then longest matching built-in phrase. A single
	// substitution pass prevents cascading replacements or conversion cycles.
	var args []string
	for _, m := range []map[string]string{overrides, dict} {
		keys := make([]string, 0, len(m))
		for key := range m {
			if key != "" {
				keys = append(keys, key)
			}
		}
		slices.SortFunc(keys, func(a, b string) int {
			if d := cmp.Compare(len(b), len(a)); d != 0 {
				return d
			}
			return strings.Compare(a, b)
		})
		for _, k := range keys {
			args = append(args, k, m[k])
		}
	}
	return strings.NewReplacer(args...)
}

func converter(o Options) *strings.Replacer {
	var dict map[string]string
	var cached *strings.Replacer
	switch o.Conversion {
	case "t2s":
		dict, cached = traditional, t2s
	case "s2t":
		dict, cached = simplified, s2t
	}
	if len(o.Overrides) == 0 {
		return cached
	}
	return build(dict, o.Overrides)
}
