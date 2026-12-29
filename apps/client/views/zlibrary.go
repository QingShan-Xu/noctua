package views

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/heartleo/zlib/apps/client/design"
	"github.com/heartleo/zlib/core/model"
	"github.com/heartleo/zlib/core/source"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const zlibraryPluginID = "noctua.zlibrary"

// magBook unifies local library editions, live Z-Library catalog books, and
// curated literary magazine entries for the scrollable editorial Home feed.
type magBook struct {
	Key         string
	Title       string
	Subtitle    string
	Author      string
	ISBN        string
	CoverQuery  string
	Channel     string // "publish" or "webnovel"
	Category    string
	Theme       string
	Motif       string
	Format      string
	Year        string
	Size        string
	ReadTime    string
	Score       string
	Badge       string
	Headline    string
	EditorNote  string
	Description string
	PullQuote   string
	AmbientHex  string
	AccentHex   string
	CoverURL    string
	SearchQuery string
	SourceName  string
	Local       *model.Book
	Source      *model.SourceBook
	Alts        []model.SourceBook
}

func (m magBook) isLocal() bool  { return m.Local != nil }
func (m magBook) isRemote() bool { return m.Source != nil && m.Source.BookURL != "" }

func (m magBook) ambientColor() s.Color {
	if m.Local != nil {
		return design.Ambient(*m.Local)
	}
	if c, err := s.ParseHex(m.AmbientHex); err == nil {
		return c
	}
	return s.Hex("#244369")
}

func (m magBook) accentColor() s.Color {
	if c, err := s.ParseHex(m.AccentHex); err == nil {
		return c
	}
	return m.ambientColor()
}

func (m magBook) coverArt() design.CoverArt {
	return design.CoverArt{
		Title:    m.Title,
		Subtitle: m.Subtitle,
		Author:   m.Author,
		Motif:    m.Motif,
		Base:     m.ambientColor(),
		Accent:   m.accentColor(),
	}
}

var editorialShowcase = []magBook{
	{
		Key:         "ed-three-body",
		Title:       "三体",
		Subtitle:    "THE THREE-BODY PROBLEM",
		Author:      "刘慈欣",
		ISBN:        "9787536692930",
		CoverQuery:  "三体",
		Channel:     "publish",
		Category:    "科幻",
		Theme:       "craft",
		Motif:       "orbit",
		Format:      "EPUB",
		Year:        "2008",
		Size:        "2.1 MB",
		ReadTime:    "约 7 小时",
		Score:       "9.5 分",
		Badge:       "推荐",
		Headline:    "三体：当物理学变成宇宙的寓言",
		EditorNote:  "用冷峻的物理学尺度重写宇宙社会学，当代华语科幻最宏阔的一声回响。",
		Description: "红岸基地向深空发出地球文明的第一声啼鸣，四光年外的三体文明正经历恒纪元与乱纪元的生死轮回。刘慈欣用近乎古典的史诗耐心，将人类文明放在光年尺度上重新称重。",
		PullQuote:   "给岁月以文明，而不是给文明以岁月。",
		AmbientHex:  "#13294B",
		AccentHex:   "#38BDF8",
		SearchQuery: "三体 刘慈欣",
	},
	{
		Key:         "ed-sapiens",
		Title:       "人类简史",
		Subtitle:    "SAPIENS: A BRIEF HISTORY",
		Author:      "尤瓦尔·赫拉利",
		ISBN:        "9787508647357",
		CoverQuery:  "人类简史",
		Category:    "历史",
		Theme:       "systems",
		Motif:       "strata",
		Format:      "EPUB",
		Year:        "2014",
		Size:        "3.4 MB",
		ReadTime:    "约 9 小时",
		Score:       "9.2 分",
		Badge:       "畅销",
		Headline:    "我们如何靠讲故事征服了地球",
		EditorNote:  "跳出朝代编年，从共同想象与故事虚构重新解释智人何以塑造现代世界。",
		Description: "从十万年前东非草原上默默无闻的智人出发，穿过认知革命、农业革命与科学革命，以锋利而轻盈的笔触审视货币、帝国、宗教与技术如何编织起现代秩序。",
		PullQuote:   "人类之所以能主宰地球，是因为我们能大规模地灵活协作。",
		AmbientHex:  "#78351A",
		AccentHex:   "#F59E0B",
		SearchQuery: "人类简史 赫拉利",
	},
	{
		Key:         "ed-solitude",
		Title:       "百年孤独",
		Subtitle:    "ONE HUNDRED YEARS OF SOLITUDE",
		Author:      "加西亚·马尔克斯",
		ISBN:        "9780060883287",
		CoverQuery:  "百年孤独",
		Category:    "文学",
		Theme:       "solitude",
		Motif:       "botanical",
		Format:      "EPUB",
		Year:        "1967",
		Size:        "1.9 MB",
		ReadTime:    "约 8 小时",
		Score:       "9.4 分",
		Badge:       "经典",
		Headline:    "马孔多的暴雨、冰块与家族记忆",
		EditorNote:  "马孔多百年的暴雨与阳光里，藏着一整代拉丁美洲人的宿命与柔情。",
		Description: "布恩迪亚家族七代人在热带雨林边缘的马孔多小镇循环往复的爱、疯狂、遗忘与孤独，构成了二十世纪最令人眩晕的长篇传奇。",
		PullQuote:   "生命中真正重要的不是你遭遇了什么，而是你记住了哪些事。",
		AmbientHex:  "#16433B",
		AccentHex:   "#34D399",
		SearchQuery: "百年孤独 马尔克斯",
	},
	{
		Key:         "ed-thinking",
		Title:       "思考，快与慢",
		Subtitle:    "THINKING, FAST AND SLOW",
		Author:      "丹尼尔·卡尼曼",
		ISBN:        "9780374533557",
		CoverQuery:  "Thinking, Fast and Slow",
		Category:    "哲学",
		Theme:       "systems",
		Motif:       "duality",
		Format:      "EPUB",
		Year:        "2011",
		Size:        "2.8 MB",
		ReadTime:    "约 11 小时",
		Score:       "9.1 分",
		Badge:       "热门",
		Headline:    "直觉为什么常常温柔地欺骗我们",
		EditorNote:  "一场关于直觉与理性的精密解剖，读完后你会重新审视自己的每一次笃定。",
		Description: "诺贝尔经济学奖得主揭示大脑中“系统 1”的直觉快思与“系统 2”的理性慢想，剖析人类在不确定性下的判断偏误与决策心理。",
		PullQuote:   "我们对自己思维局限的盲视，远比想象中更深刻。",
		AmbientHex:  "#3F2359",
		AccentHex:   "#C084FC",
		SearchQuery: "思考快与慢 卡尼曼",
	},
	{
		Key:         "ed-design-everyday",
		Title:       "设计心理学",
		Subtitle:    "THE DESIGN OF EVERYDAY THINGS",
		Author:      "唐·诺曼",
		ISBN:        "9780465050659",
		CoverQuery:  "The Design of Everyday Things",
		Category:    "设计",
		Theme:       "craft",
		Motif:       "bauhaus",
		Format:      "EPUB",
		Year:        "2013",
		Size:        "4.6 MB",
		ReadTime:    "约 6 小时",
		Score:       "9.0 分",
		Badge:       "经典",
		Headline:    "为什么一扇门就能讲透交互的本质",
		EditorNote:  "从一扇总让人推错的门出发，讲透克制、清晰与以人为本的交互秩序。",
		Description: "系统阐释示能、意符、映射、反馈与概念模型，帮助设计师和工程师在复杂功能与自然直觉之间找到优雅平衡。",
		PullQuote:   "好的设计实际上比糟糕的设计更难被察觉。",
		AmbientHex:  "#6B1F2E",
		AccentHex:   "#FB7185",
		SearchQuery: "设计心理学 唐诺曼",
	},
	{
		Key:         "ed-walden",
		Title:       "瓦尔登湖",
		Subtitle:    "WALDEN; OR, LIFE IN THE WOODS",
		Author:      "亨利·戴维·梭罗",
		ISBN:        "9780807014257",
		CoverQuery:  "Walden",
		Category:    "文学",
		Theme:       "solitude",
		Motif:       "lake",
		Format:      "EPUB",
		Year:        "1854",
		Size:        "1.4 MB",
		ReadTime:    "约 5 小时",
		Score:       "9.0 分",
		Badge:       "散文",
		Headline:    "在林间木屋里重新测量时间的尺度",
		EditorNote:  "在林间湖畔搭起一间木屋，用两年简朴生活换来一部清澈的灵魂笔记。",
		Description: "梭罗独居马萨诸塞州瓦尔登湖畔两年两月零两天的沉思录，以极简的生活实验探问自由、自然、时间与内心丰盈。",
		PullQuote:   "我步入丛林，因为我希望生活得有意义，吸取生命的所有精髓。",
		AmbientHex:  "#184234",
		AccentHex:   "#4ADE80",
		SearchQuery: "瓦尔登湖 梭罗",
	},
	{
		Key:         "ed-ddia",
		Title:       "数据密集型应用系统设计",
		Subtitle:    "DESIGNING DATA-INTENSIVE APPS",
		Author:      "Martin Kleppmann",
		ISBN:        "9781449373320",
		CoverQuery:  "Designing Data-Intensive Applications",
		Category:    "技术",
		Theme:       "craft",
		Motif:       "lattice",
		Format:      "EPUB",
		Year:        "2017",
		Size:        "9.2 MB",
		ReadTime:    "约 16 小时",
		Score:       "9.7 分",
		Badge:       "推荐",
		Headline:    "写给系统建造者的现代工程圣经",
		EditorNote:  "把分布式系统从玄学讲成清晰严谨的工程结构，常读常新的案头巨著。",
		Description: "深入拆解现代存储引擎、复制、分区、分布式事务与流式处理架构，构建高可靠、可扩展软件系统的工程路线图。",
		PullQuote:   "理解底层原理，是在技术浪潮中保持清醒的唯一锚点。",
		AmbientHex:  "#15314B",
		AccentHex:   "#60A5FA",
		SearchQuery: "Designing Data-Intensive Applications",
	},
	{
		Key:         "ed-guns-germs",
		Title:       "枪炮、病菌与钢铁",
		Subtitle:    "GUNS, GERMS, AND STEEL",
		Author:      "贾雷德·戴蒙德",
		ISBN:        "9780393317558",
		CoverQuery:  "Guns, Germs, and Steel",
		Category:    "历史",
		Theme:       "systems",
		Motif:       "compass",
		Format:      "EPUB",
		Year:        "1997",
		Size:        "2.9 MB",
		ReadTime:    "约 10 小时",
		Score:       "9.1 分",
		Badge:       "获奖",
		Headline:    "地理轴线如何悄然决定了人类文明的分岔",
		EditorNote:  "站在大陆轴线与作物驯化的高空视角，冷静回答人类文明分岔的源头。",
		Description: "从地理轴线、动植物驯化与生态条件出发，解释为什么不同大陆在过去一万三千年间走上了截然不同的历史轨迹。",
		PullQuote:   "不同民族的历史遵循不同的道路，是环境差异使然。",
		AmbientHex:  "#53331C",
		AccentHex:   "#FBBF24",
		SearchQuery: "枪炮病菌与钢铁",
	},
	{
		Key:         "ed-meditations",
		Title:       "沉思录",
		Subtitle:    "MEDITATIONS",
		Author:      "马可·奥勒留",
		ISBN:        "9780812968255",
		CoverQuery:  "Meditations Marcus Aurelius",
		Category:    "哲学",
		Theme:       "solitude",
		Motif:       "marble",
		Format:      "EPUB",
		Year:        "180",
		Size:        "1.1 MB",
		ReadTime:    "约 4 小时",
		Score:       "9.2 分",
		Badge:       "经典",
		Headline:    "写给自己的深夜备忘录，穿越两千年的清醒",
		EditorNote:  "一本从未打算出版的私人日记，却成为两千年后仍最抚慰人心的清醒之书。",
		Description: "罗马皇帝在军旅账篷中写给自己的哲学笔记，在动荡无常的世事里锤炼内在秩序、克制与从容。",
		PullQuote:   "你的生活品质，取决于你思想的品质。",
		AmbientHex:  "#262C42",
		AccentHex:   "#93C5FD",
		SearchQuery: "沉思录 马可奥勒留",
	},
	{
		Key:         "ed-dune",
		Title:       "沙丘",
		Subtitle:    "DUNE",
		Author:      "弗兰克·赫伯特",
		ISBN:        "9780441172719",
		CoverQuery:  "Dune Frank Herbert",
		Category:    "科幻",
		Theme:       "craft",
		Motif:       "dunes",
		Format:      "EPUB",
		Year:        "1965",
		Size:        "2.6 MB",
		ReadTime:    "约 12 小时",
		Score:       "9.3 分",
		Badge:       "获奖",
		Headline:    "厄拉科斯的沙海、香料与生态史诗",
		EditorNote:  "将生态学、政治寓言与沙漠神话熔铸一炉，奠定现代太空歌剧的质感基准。",
		Description: "在浩瀚无垠的厄拉科斯沙漠星球上，围绕宇宙最珍贵的香料展开的生态、家族与宿命史诗。",
		PullQuote:   "恐惧是思维的杀手，恐惧是带来彻底毁灭的小小死神。",
		AmbientHex:  "#5F3818",
		AccentHex:   "#FDBA74",
		SearchQuery: "沙丘 赫伯特",
	},
	{
		Key:         "ed-siddhartha",
		Title:       "悉达多",
		Subtitle:    "SIDDHARTHA",
		Author:      "赫尔曼·黑塞",
		ISBN:        "9780553208849",
		CoverQuery:  "Siddhartha Hermann Hesse",
		Category:    "文学",
		Theme:       "solitude",
		Motif:       "lake",
		Format:      "EPUB",
		Year:        "1922",
		Size:        "960 KB",
		ReadTime:    "约 3 小时",
		Score:       "9.3 分",
		Badge:       "经典",
		Headline:    "渡口与河流：一个人如何真正成为自己",
		EditorNote:  "黑塞用如水流般澄澈的语言写尽一个灵魂从苦修、入世到倾听河流的一生。",
		Description: "婆罗门之子悉达多离开家门，历经沙门苦修、尘世浮华与深沉厌倦，最终在河畔摆渡人身边听见了万物合一的声音。",
		PullQuote:   "知识可以传授，但智慧不能；人们可以找到智慧，却无法说教。",
		AmbientHex:  "#23413B",
		AccentHex:   "#6EE7B7",
		SearchQuery: "悉达多 黑塞",
	},
	{
		Key:         "ed-moon-sixpence",
		Title:       "月亮与六便士",
		Subtitle:    "THE MOON AND SIXPENCE",
		Author:      "毛姆",
		ISBN:        "9780140185263",
		CoverQuery:  "The Moon and Sixpence",
		Channel:     "publish",
		Category:    "文学",
		Theme:       "solitude",
		Motif:       "strata",
		Format:      "EPUB",
		Year:        "1919",
		Size:        "1.3 MB",
		ReadTime:    "约 5 小时",
		Score:       "9.1 分",
		Badge:       "经典",
		Headline:    "满地都是六便士，他却抬头看见了月亮",
		EditorNote:  "毛姆最犀利的一把手术刀，剖开体面中产生活与孤绝艺术冲动之间的永恒裂痕。",
		Description: "以高更为原型，讲述伦敦证券经纪人思特里克兰德在中年抛弃一切，奔赴巴黎与塔希提岛追逐炽烈绘画理想的故事。",
		PullQuote:   "我总觉得大多数人这样度过一生好像欠缺点什么。",
		AmbientHex:  "#2E2B4A",
		AccentHex:   "#FDE047",
		SearchQuery: "月亮与六便士 毛姆",
	},
	{
		Key:         "ed-baiyexing",
		Title:       "白夜行",
		Subtitle:    "JOURNEY UNDER THE MIDNIGHT SUN",
		Author:      "东野圭吾",
		ISBN:        "9787544258609",
		CoverQuery:  "白夜行",
		Channel:     "publish",
		Category:    "悬疑",
		Theme:       "solitude",
		Motif:       "duality",
		Format:      "EPUB",
		Year:        "2013",
		Size:        "1.7 MB",
		ReadTime:    "约 8 小时",
		Score:       "9.4 分",
		Badge:       "畅销",
		Headline:    "只在黑夜里牵手行走的十九年",
		EditorNote:  "冷峻精密的多视角叙事，把一桩旧案拉成横跨十九年的人性深渊。",
		Description: "大阪废楼里的一起命案，将少年桐原亮司与少女西本雪穗的命运彻底锁在一起。两个人在白昼形同陌路，却在阴影里彼此共生。",
		PullQuote:   "我的天空里没有太阳，总是黑夜，但并不暗，因为有东西代替了太阳。",
		AmbientHex:  "#1C2638",
		AccentHex:   "#94A3B8",
		SearchQuery: "白夜行 东野圭吾",
	},
	{
		Key:         "ed-to-live",
		Title:       "活着",
		Subtitle:    "TO LIVE",
		Author:      "余华",
		ISBN:        "9787506365437",
		CoverQuery:  "活着 余华",
		Channel:     "publish",
		Category:    "小说",
		Theme:       "solitude",
		Motif:       "strata",
		Format:      "EPUB",
		Year:        "2012",
		Size:        "890 KB",
		ReadTime:    "约 4 小时",
		Score:       "9.4 分",
		Badge:       "经典",
		Headline:    "人是为了活着本身而活着的",
		EditorNote:  "用最平静的口吻写尽半个世纪的沧桑，克制而有千钧之力。",
		Description: "在大时代变迁中，福贵一家历经兴衰离散，最终只剩老人和一头老牛相伴在田埂上，平静讲述一生悲欢。",
		PullQuote:   "人是为了活着本身而活着的，而不是为了活着之外的任何事物所活着。",
		AmbientHex:  "#5A301F",
		AccentHex:   "#F59E0B",
		SearchQuery: "活着 余华",
	},
	{
		Key:         "ed-zhishen",
		Title:       "置身事内",
		Subtitle:    "CHINA'S GOVERNMENT & ECONOMIC GROWTH",
		Author:      "兰小欢",
		ISBN:        "9787208171336",
		CoverQuery:  "置身事内",
		Channel:     "publish",
		Category:    "社科",
		Theme:       "systems",
		Motif:       "lattice",
		Format:      "EPUB",
		Year:        "2021",
		Size:        "2.3 MB",
		ReadTime:    "约 7 小时",
		Score:       "9.3 分",
		Badge:       "热门",
		Headline:    "看懂地方经济与日常生活的底层逻辑",
		EditorNote:  "把财政、土地、产业与城市化讲得通俗透彻，近几年最耐读的中国经济入门书。",
		Description: "从微观事权与财税激励切入，串联起地方发展、工业化、城市化与宏观失衡，帮助普通读者理解身边真实世界的运行机制。",
		PullQuote:   "了解政府，才能了解中国经济的真实脉络。",
		AmbientHex:  "#1C3A4E",
		AccentHex:   "#38BDF8",
		SearchQuery: "置身事内 兰小欢",
	},
	{
		Key:         "ed-orient-express",
		Title:       "东方快车谋杀案",
		Subtitle:    "MURDER ON THE ORIENT EXPRESS",
		Author:      "阿加莎·克里斯蒂",
		ISBN:        "9780062693662",
		CoverQuery:  "Murder on the Orient Express",
		Channel:     "publish",
		Category:    "悬疑",
		Theme:       "craft",
		Motif:       "compass",
		Format:      "EPUB",
		Year:        "1934",
		Size:        "1.1 MB",
		ReadTime:    "约 5 小时",
		Score:       "9.1 分",
		Badge:       "经典",
		Headline:    "暴风雪列车上的十二个不在场证明",
		EditorNote:  "密室推理的教科书级范本，结局的反转与道德拷问至今无人超越。",
		Description: "大雪封路，豪华的东方快车停在荒野之中，一节车厢里发生了离奇凶案，大侦探波洛必须在有限的线索里识破全员谎言。",
		PullQuote:   "不可能的事情不会发生，因此看似不可能的必然是事实。",
		AmbientHex:  "#2C223B",
		AccentHex:   "#C084FC",
		SearchQuery: "东方快车谋杀案 阿加莎",
	},
	{
		Key:         "ed-guimi",
		Title:       "诡秘之主",
		Subtitle:    "LORD OF THE MYSTERIES",
		Author:      "爱潜水的乌贼",
		CoverQuery:  "诡秘之主",
		Channel:     "webnovel",
		Category:    "玄幻",
		Theme:       "craft",
		Motif:       "orbit",
		Format:      "EPUB",
		Year:        "2020",
		Size:        "8.6 MB",
		ReadTime:    "约 45 小时",
		Score:       "9.5 分",
		Badge:       "热门",
		Headline:    "蒸汽、魔药与克苏鲁式的异界史诗",
		EditorNote:  "二十二条神之途径与维多利亚蒸汽朋克世界观严丝合缝，近年网文巅峰代表作。",
		Description: "蒸汽与机械的浪潮中，周明瑞醒来成为克莱恩·莫雷蒂，在塔罗会、古老教会与隐秘序列交织的迷雾世界里一步步窥见真相。",
		PullQuote:   "我们是守护者，也是一群时刻对抗着危险和疯狂的可怜虫。",
		AmbientHex:  "#1C1E33",
		AccentHex:   "#818CF8",
		SearchQuery: "诡秘之主 爱潜水的乌贼",
	},
	{
		Key:         "ed-fanren",
		Title:       "凡人修仙传",
		Subtitle:    "A RECORD OF A MORTAL'S JOURNEY",
		Author:      "忘语",
		CoverQuery:  "凡人修仙传",
		Channel:     "webnovel",
		Category:    "仙侠",
		Theme:       "solitude",
		Motif:       "lake",
		Format:      "EPUB",
		Year:        "2013",
		Size:        "12.4 MB",
		ReadTime:    "约 60 小时",
		Score:       "9.3 分",
		Badge:       "经典",
		Headline:    "山村穷小子以谨慎和毅力问道长生",
		EditorNote:  "开创凡人流修仙体系，不靠天降光环，靠步步为营写出真实残酷的修真世界。",
		Description: "资质平庸的山村少年韩立偶然踏入江湖小门派，凭一尊神秘小瓶与极度谨慎的心性，从炼气期一路披荆斩棘步入大道。",
		PullQuote:   "修仙之路漫漫，唯有步步谨慎，方能行稳致远。",
		AmbientHex:  "#163832",
		AccentHex:   "#34D399",
		SearchQuery: "凡人修仙传 忘语",
	},
	{
		Key:         "ed-zhuxian",
		Title:       "诛仙",
		Subtitle:    "JADE DYNASTY",
		Author:      "萧鼎",
		CoverQuery:  "诛仙一",
		Channel:     "webnovel",
		Category:    "仙侠",
		Theme:       "solitude",
		Motif:       "dunes",
		Format:      "EPUB",
		Year:        "2007",
		Size:        "3.2 MB",
		ReadTime:    "约 18 小时",
		Score:       "9.2 分",
		Badge:       "经典",
		Headline:    "天地不仁，以万物为刍狗",
		EditorNote:  "东方古典仙侠的浪漫与苍凉写到极致，一代读者的青春记忆。",
		Description: "草庙村少年张小凡历经巨变拜入青云门，在正邪对立与痴情宿命之间挣扎沉浮，写尽爱恨纠葛与江湖侠气。",
		PullQuote:   "铃铛咽，百花凋，人影渐瘦鬓如霜。",
		AmbientHex:  "#213347",
		AccentHex:   "#60A5FA",
		SearchQuery: "诛仙 萧鼎",
	},
	{
		Key:         "ed-dafeng",
		Title:       "大奉打更人",
		Subtitle:    "GUARDIANS OF THE DAFENG",
		Author:      "卖报小郎君",
		CoverQuery:  "大奉打更人",
		Channel:     "webnovel",
		Category:    "玄幻",
		Theme:       "systems",
		Motif:       "compass",
		Format:      "EPUB",
		Year:        "2021",
		Size:        "7.4 MB",
		ReadTime:    "约 38 小时",
		Score:       "9.1 分",
		Badge:       "热门",
		Headline:    "庙堂探案与武道儒释交织的热血爽文",
		EditorNote:  "节奏明快、悬案不断，把朝堂博弈、市井烟火与高燃群像揉在一起。",
		Description: "现代警校毕业生许七安穿越到儒释道巫妖并存的大奉王朝，从一桩税银失窃案起步，一步步卷入朝堂与江湖风暴。",
		PullQuote:   "尔食尔禄，民膏民脂，下民易虐，上天难欺。",
		AmbientHex:  "#59261E",
		AccentHex:   "#FB923C",
		SearchQuery: "大奉打更人 卖报小郎君",
	},
	{
		Key:         "ed-quanzhi",
		Title:       "全职高手",
		Subtitle:    "THE KING'S AVATAR",
		Author:      "蝴蝶蓝",
		ISBN:        "9787539951300",
		CoverQuery:  "全职高手 蝴蝶蓝",
		Channel:     "webnovel",
		Category:    "都市",
		Theme:       "craft",
		Motif:       "bauhaus",
		Format:      "EPUB",
		Year:        "2014",
		Size:        "9.1 MB",
		ReadTime:    "约 48 小时",
		Score:       "9.3 分",
		Badge:       "热门",
		Headline:    "离开巅峰之后，再打回荣耀之巅",
		EditorNote:  "群像塑造和赛场节奏堪称一绝，纯粹干净的电竞热血长篇。",
		Description: "网游荣耀教科书级大神叶修被俱乐部驱逐后，在兴欣网吧当起网管，手持一把未完成的千机伞重返职业赛场。",
		PullQuote:   "荣耀，从来不是一个人的游戏。",
		AmbientHex:  "#6B1F2E",
		AccentHex:   "#FB7185",
		SearchQuery: "全职高手 蝴蝶蓝",
	},
	{
		Key:         "ed-doupocangqiong",
		Title:       "斗破苍穹",
		Subtitle:    "BATTLE THROUGH THE HEAVENS",
		Author:      "天蚕土豆",
		CoverQuery:  "斗破苍穹",
		Channel:     "webnovel",
		Category:    "玄幻",
		Theme:       "craft",
		Motif:       "dunes",
		Format:      "EPUB",
		Year:        "2011",
		Size:        "8.2 MB",
		ReadTime:    "约 42 小时",
		Score:       "8.9 分",
		Badge:       "经典",
		Headline:    "三十年河东，三十年河西",
		EditorNote:  "节奏酣畅淋漓的经典退婚流玄幻开山作，升级体系清晰爽快。",
		Description: "曾经的天才少年萧炎跌落谷底三年，在戒指中苏醒的药老相助下重新踏上斗气大陆的巅峰之路。",
		PullQuote:   "三十年河东，三十年河西，莫欺少年穷。",
		AmbientHex:  "#632C15",
		AccentHex:   "#F97316",
		SearchQuery: "斗破苍穹 天蚕土豆",
	},
	{
		Key:         "ed-sao",
		Title:       "刀剑神域",
		Subtitle:    "SWORD ART ONLINE",
		Author:      "川原砾",
		ISBN:        "9780316371247",
		CoverQuery:  "Sword Art Online 1",
		Channel:     "webnovel",
		Category:    "轻小说",
		Theme:       "craft",
		Motif:       "orbit",
		Format:      "EPUB",
		Year:        "2012",
		Size:        "1.8 MB",
		ReadTime:    "约 6 小时",
		Score:       "9.0 分",
		Badge:       "热门",
		Headline:    "被困在浮游城艾恩葛朗特的生死攻略",
		EditorNote:  "虚拟现实题材轻小说代表作，设定利落、情感真挚，读起来轻松停不下来。",
		Description: "一万名玩家登录次世代 VR 网游《SAO》后发现无法登出，唯有通关一百层浮游城才能回到现实世界。",
		PullQuote:   "这虽然是游戏，但可不是闹着玩的。",
		AmbientHex:  "#162D4A",
		AccentHex:   "#38BDF8",
		SearchQuery: "刀剑神域 川原砾",
	},
	{
		Key:         "ed-spice-wolf",
		Title:       "狼与香辛料",
		Subtitle:    "SPICE AND WOLF",
		Author:      "支仓冻砂",
		ISBN:        "9780759531048",
		CoverQuery:  "Spice and Wolf Vol 1",
		Channel:     "webnovel",
		Category:    "轻小说",
		Theme:       "solitude",
		Motif:       "strata",
		Format:      "EPUB",
		Year:        "2009",
		Size:        "1.5 MB",
		ReadTime:    "约 5 小时",
		Score:       "9.2 分",
		Badge:       "口碑",
		Headline:    "行商与贤狼的中世纪经济奇幻旅途",
		EditorNote:  "少见的硬核商战与细腻对话结合的轻小说，像一杯温热微甜的苹果酒。",
		Description: "旅行商人罗伦斯在麦田里邂逅自称丰收之神的少女赫萝，两人结伴北行，在银币、毛皮与商路博弈间展开温柔旅途。",
		PullQuote:   "孤单是会致命的，所以才需要同行的旅伴。",
		AmbientHex:  "#6B421B",
		AccentHex:   "#FBBF24",
		SearchQuery: "狼与香辛料 支仓冻砂",
	},
}

func (v *View) zlibraryPlugin() (model.InstalledPlugin, bool) {
	for _, pl := range v.Plugins {
		if pl.Manifest.ID == zlibraryPluginID {
			return pl, true
		}
	}
	return model.InstalledPlugin{}, false
}

func (v *View) visibleHomeSources() []model.HomeSourceInfo {
	var out []model.HomeSourceInfo
	for _, src := range v.homeSources {
		if src.Enabled && src.ShowOnHome {
			out = append(out, src)
		}
	}
	return out
}

func (v *View) multiSourceActive() bool {
	return len(v.visibleHomeSources()) >= 2
}

func (v *View) findVisibleHomeSource(id string) (model.HomeSourceInfo, bool) {
	if id == "" {
		return model.HomeSourceInfo{}, false
	}
	for _, src := range v.visibleHomeSources() {
		if src.ID == id {
			return src, true
		}
	}
	return model.HomeSourceInfo{}, false
}

func (v *View) activeRankSource() (model.HomeSourceInfo, bool) {
	vis := v.visibleHomeSources()
	if len(vis) == 0 {
		return model.HomeSourceInfo{}, false
	}
	if v.rankSourceID != "" {
		for _, src := range vis {
			if src.ID == v.rankSourceID {
				return src, true
			}
		}
	}
	return vis[0], true
}

func defaultRankCharts() []model.SourceChart {
	return []model.SourceChart{
		{ID: "popular", Name: "热门"},
		{ID: "recommended", Name: "推荐"},
		{ID: "newest", Name: "新书"},
		{ID: "rating", Name: "口碑"},
	}
}

func (v *View) activeRankCharts() []model.SourceChart {
	if !v.multiSourceActive() {
		return defaultRankCharts()
	}
	src, ok := v.activeRankSource()
	if ok && len(src.Charts) > 0 {
		return src.Charts
	}
	return []model.SourceChart{{ID: "", Name: "最新"}}
}

func (v *View) effectiveRankChartID() string {
	charts := v.activeRankCharts()
	if len(charts) == 0 {
		return ""
	}
	for _, ch := range charts {
		if ch.ID == v.rankChartID {
			return ch.ID
		}
	}
	return charts[0].ID
}

func (v *View) isPluginSource(sourceID string) bool {
	if sourceID == "" || sourceID == zlibraryPluginID {
		return true
	}
	for _, src := range v.homeSources {
		if src.ID == sourceID {
			return src.Kind == model.SourceKindPlugin
		}
	}
	for _, pl := range v.Plugins {
		if pl.Manifest.ID == sourceID {
			return true
		}
	}
	return false
}

func (v *View) enabledExternalSourceCount() int {
	if len(v.homeSources) > 0 {
		n := 0
		for _, s := range v.homeSources {
			if s.Enabled {
				n++
			}
		}
		return n
	}
	n := 0
	for _, pl := range v.Plugins {
		if pl.Enabled && slices.Contains(pl.Manifest.Capabilities, model.PluginCapContentSource) {
			n++
		}
	}
	for _, src := range v.Sources {
		if src.Enabled {
			n++
		}
	}
	return n
}

func (v *View) shouldLoadHomeAggregate() bool {
	vis := v.visibleHomeSources()
	if len(vis) == 0 {
		return false
	}
	if len(vis) >= 2 {
		return true
	}
	return vis[0].ID != zlibraryPluginID
}

func (v *View) loadHomeSources() {
	if v.Client == nil || v.Context == nil {
		return
	}
	post := v.Context.Post
	v.jobs.Go(func() {
		sources, err := v.Client.ListHomeSources(v.ctx)
		if err != nil || v.ctx.Err() != nil {
			return
		}
		post(func() {
			if v.ctx.Err() != nil {
				return
			}
			v.homeSources = sources
			vis := v.visibleHomeSources()
			if v.activeSourceID != "" {
				if _, ok := v.findVisibleHomeSource(v.activeSourceID); !ok {
					v.activeSourceID = ""
					v.activeNativeCat = ""
					v.sourceFeedBooks = nil
					v.sourceFeedKey = ""
				}
			}
			if len(vis) >= 2 {
				src, ok := v.findVisibleHomeSource(v.rankSourceID)
				if !ok {
					src = vis[0]
					v.rankSourceID = src.ID
					if len(src.Charts) > 0 {
						v.rankChartID = src.Charts[0].ID
					} else {
						v.rankChartID = ""
					}
				} else if v.rankChartID == "" && len(src.Charts) > 0 {
					v.rankChartID = src.Charts[0].ID
				}
			} else {
				v.activeSourceID = ""
				v.activeNativeCat = ""
				v.sourceFeedBooks = nil
				v.sourceFeedKey = ""
				v.rankChartBooks = nil
				v.rankChartKey = ""
			}
			if !v.shouldLoadHomeAggregate() {
				v.homeAgg = source.AggregateResult{}
				v.homeAggKey = ""
			}
			v.changed()
			if v.shouldLoadHomeAggregate() {
				v.loadHomeAggregate(false)
			}
			if v.multiSourceActive() {
				v.loadRankChart(false)
			}
		})
	})
}

func (v *View) loadHomeAggregate(force bool) {
	if v.Client == nil || v.Context == nil {
		return
	}
	vis := v.visibleHomeSources()
	if len(vis) == 0 {
		v.homeAgg = source.AggregateResult{}
		v.homeAggKey = ""
		return
	}
	ids := make([]string, len(vis))
	for i, src := range vis {
		ids[i] = src.ID
	}
	cat := v.homeCategory
	key := strings.Join(ids, ",") + "|" + cat
	if !force && v.homeAggKey == key && (len(v.homeAgg.Merged) > 0 || len(v.homeAgg.Swimlanes) > 0) {
		return
	}
	v.homeAggKey = key
	post := v.Context.Post
	v.jobs.Go(func() {
		res, err := v.Client.DiscoverHomeAggregated(v.ctx, cat, 1)
		if err != nil || v.ctx.Err() != nil {
			return
		}
		post(func() {
			if v.ctx.Err() != nil || v.homeAggKey != key {
				return
			}
			v.homeAgg = res
			v.changed()
		})
	})
}

func (v *View) loadRankChart(force bool) {
	if v.Client == nil || v.Context == nil || !v.multiSourceActive() {
		return
	}
	src, ok := v.activeRankSource()
	if !ok {
		return
	}
	chartID := v.effectiveRankChartID()
	cat := v.homeCategory
	key := src.ID + "|" + chartID + "|" + cat
	if !force && v.rankChartKey == key && len(v.rankChartBooks) > 0 {
		return
	}
	v.rankChartKey = key
	v.rankChartBooks = nil
	post := v.Context.Post
	v.jobs.Go(func() {
		books, err := v.Client.DiscoverSourceChart(v.ctx, src.ID, chartID, cat, 1)
		if v.ctx.Err() != nil {
			return
		}
		post(func() {
			if v.ctx.Err() != nil || v.rankChartKey != key {
				return
			}
			if err == nil {
				v.rankChartBooks = books
			}
			v.changed()
		})
	})
}

func (v *View) loadActiveSourceFeed(force bool) {
	if v.Client == nil || v.Context == nil || v.activeSourceID == "" {
		return
	}
	srcID := v.activeSourceID
	cat := v.activeNativeCat
	if cat == "" {
		cat = v.homeCategory
	}
	key := srcID + "|" + cat
	if !force && v.sourceFeedKey == key && len(v.sourceFeedBooks) > 0 {
		return
	}
	v.sourceFeedKey = key
	v.sourceFeedBooks = nil
	isPlugin := v.isPluginSource(srcID)
	post := v.Context.Post
	v.jobs.Go(func() {
		var (
			books []model.SourceBook
			err   error
		)
		if isPlugin {
			books, err = v.Client.DiscoverPlugin(v.ctx, srcID, cat, 1)
		} else {
			books, err = v.Client.DiscoverSourceChart(v.ctx, srcID, "", cat, 1)
		}
		if v.ctx.Err() != nil {
			return
		}
		post(func() {
			if v.ctx.Err() != nil || v.sourceFeedKey != key {
				return
			}
			if err == nil {
				v.sourceFeedBooks = books
			}
			v.changed()
		})
	})
}

func (v *View) loadZLibraryStatus() {
	pl, ok := v.zlibraryPlugin()
	if !ok || !pl.Enabled {
		v.zlibLoaded = true
		v.zlibLoggedIn = false
		return
	}
	v.work(func(ctx context.Context) error {
		res, err := v.Client.CallPlugin(ctx, zlibraryPluginID, "status")
		if err != nil {
			return nil
		}
		var st struct {
			LoggedIn bool   `json:"loggedIn"`
			Domain   string `json:"domain"`
			UserID   string `json:"userId"`
			Email    string `json:"email"`
		}
		if json.Unmarshal(res.Result, &st) == nil {
			v.Context.Post(func() {
				if v.ctx.Err() != nil {
					return
				}
				v.zlibLoaded = true
				v.zlibLoggedIn = st.LoggedIn
				if st.Domain != "" {
					v.zlibDomain = st.Domain
					if v.fields["zlib_domain"] == nil || v.fields["zlib_domain"].Peek() == "" {
						v.fieldValue("zlib_domain", st.Domain).Set(st.Domain)
					}
				}
				v.zlibUserID = st.UserID
				v.zlibEmail = st.Email
				v.changed()
				if st.LoggedIn && len(v.zlibRec) == 0 && len(v.zlibPop) == 0 && !v.zlibLoading {
					v.refreshZLibraryFeeds()
				}
			})
		}
		return nil
	}, nil)
}

func (v *View) refreshZLibraryFeeds() {
	pl, ok := v.zlibraryPlugin()
	if !ok || !pl.Enabled || !v.zlibLoggedIn {
		return
	}
	v.zlibLoading = true
	v.zlibStatusErr = ""
	v.zlibPage = 1
	v.changed()
	post := v.Context.Post
	v.jobs.Go(func() {
		rec, errRec := v.Client.DiscoverPlugin(v.ctx, zlibraryPluginID, "recommended", 1)
		pop, errPop := v.Client.DiscoverPlugin(v.ctx, zlibraryPluginID, "popular", 1)
		if v.ctx.Err() != nil {
			return
		}
		post(func() {
			if v.ctx.Err() != nil {
				return
			}
			v.zlibLoading = false
			if errRec == nil && len(rec) > 0 {
				v.zlibRec = rec
			}
			if errPop == nil && len(pop) > 0 {
				v.zlibPop = pop
			}
			if errRec != nil && errPop != nil {
				v.zlibStatusErr = errRec.Error()
			}
			v.changed()
		})
	})
}

func (v *View) loadZLibraryCategory(cat string, page int) {
	if v.Client == nil || v.Context == nil || !v.zlibLoggedIn || cat == "" {
		return
	}
	queryMap := map[string]string{
		"文学":  "q:文学",
		"小说":  "q:小说",
		"科幻":  "q:科幻",
		"悬疑":  "q:悬疑",
		"历史":  "q:历史",
		"社科":  "q:社科",
		"哲学":  "q:哲学",
		"技术":  "q:编程",
		"设计":  "q:设计",
		"玄幻":  "q:玄幻",
		"仙侠":  "q:仙侠",
		"都市":  "q:都市",
		"轻小说": "q:轻小说",
	}
	key, ok := queryMap[cat]
	if !ok {
		return
	}
	if page <= 1 && v.zlibCatKey == cat && len(v.zlibCatBooks) > 0 {
		return
	}
	v.zlibCatKey = cat
	v.zlibPage = max(1, page)
	v.zlibLoading = true
	v.changed()
	post := v.Context.Post
	v.jobs.Go(func() {
		books, err := v.Client.DiscoverPlugin(v.ctx, zlibraryPluginID, key, max(1, page))
		if v.ctx.Err() != nil {
			return
		}
		post(func() {
			if v.ctx.Err() != nil {
				return
			}
			v.zlibLoading = false
			if err == nil && v.zlibCatKey == cat {
				if page <= 1 {
					v.zlibCatBooks = books
				} else {
					v.zlibCatBooks = append(v.zlibCatBooks, books...)
				}
			}
			v.changed()
		})
	})
}

func (v *View) loadMoreZLibraryFeed() {
	if !v.zlibLoggedIn || v.zlibLoading {
		return
	}
	nextPage := max(2, v.zlibPage+1)
	if v.homeCategory != "" {
		v.loadZLibraryCategory(v.homeCategory, nextPage)
		return
	}
	v.zlibPage = nextPage
	v.zlibLoading = true
	v.changed()
	post := v.Context.Post
	v.jobs.Go(func() {
		books, err := v.Client.DiscoverPlugin(v.ctx, zlibraryPluginID, "q:经典", nextPage)
		if v.ctx.Err() != nil {
			return
		}
		post(func() {
			if v.ctx.Err() != nil {
				return
			}
			v.zlibLoading = false
			if !v.fail(err) && len(books) > 0 {
				v.zlibRec = append(v.zlibRec, books...)
			}
			v.changed()
		})
	})
}

func acquireKey(sourceID, ref string) string {
	if sourceID == "" {
		sourceID = zlibraryPluginID
	}
	return sourceID + "\x00" + ref
}

func (v *View) isAcquiring(sourceID, ref string) bool {
	if v.zlibAcquiring == "" || ref == "" {
		return false
	}
	return v.zlibAcquiring == ref || v.zlibAcquiring == acquireKey(sourceID, ref)
}

func (v *View) acquireZLibraryBook(ref, title string) {
	v.acquireFromSource(zlibraryPluginID, ref, title)
}

func (v *View) acquireSourceBook(sb model.SourceBook) {
	sourceID := sb.SourceID
	if sourceID == "" {
		sourceID = zlibraryPluginID
	}
	ref := sb.BookURL
	if !v.isPluginSource(sourceID) && strings.TrimSpace(sb.DownloadURL) != "" {
		ref = strings.TrimSpace(sb.DownloadURL)
	}
	v.acquireFromSource(sourceID, ref, sb.Title)
}

func (v *View) acquireFromSource(sourceID, ref, title string) {
	if v.Client == nil || v.Context == nil || ref == "" || v.zlibAcquiring != "" {
		return
	}
	if sourceID == "" {
		sourceID = zlibraryPluginID
	}
	isPlugin := v.isPluginSource(sourceID)
	v.zlibAcquiring = acquireKey(sourceID, ref)
	v.changed()
	post := v.Context.Post
	v.jobs.Go(func() {
		var (
			b   *model.Book
			err error
		)
		if isPlugin {
			b, err = v.Client.AcquireFromPlugin(v.ctx, sourceID, ref)
		} else {
			err = v.Client.Article(v.ctx, ref)
		}
		if v.ctx.Err() != nil {
			return
		}
		post(func() {
			if v.ctx.Err() != nil {
				return
			}
			v.zlibAcquiring = ""
			if !v.fail(err) {
				v.Refresh()
				if b != nil {
					v.Context.Toast("已下载入库：《" + b.Title + "》")
					v.magDetail = nil
					v.Open(*b, nil)
					return
				}
				v.Context.Toast("已下载入库：《" + title + "》")
				v.magDetail = nil
			}
			v.changed()
		})
	})
}

func (v *View) searchZLibraryForDetail(query string) {
	if !v.zlibLoggedIn || strings.TrimSpace(query) == "" {
		return
	}
	v.magSearching = true
	v.magSearchHits = nil
	v.changed()
	post := v.Context.Post
	v.jobs.Go(func() {
		hits, err := v.Client.SearchPlugin(v.ctx, zlibraryPluginID, query, 1)
		if v.ctx.Err() != nil {
			return
		}
		post(func() {
			if v.ctx.Err() != nil {
				return
			}
			v.magSearching = false
			if !v.fail(err) {
				v.magSearchHits = hits
			}
			v.changed()
		})
	})
}

// magCoverSignal resolves a real photographic book cover via local disk cache,
// direct CoverURL (Z-Library / Open Library / Douban), or metasource ISBN/title lookup.
func (v *View) magCoverSignal(m magBook) *ui.Signal[*ui.Bitmap] {
	if m.Local != nil && m.Local.CoverHash != "" {
		return v.coverSignal(*m.Local)
	}
	cacheKey := m.Key
	if cacheKey == "" {
		cacheKey = m.CoverURL
	}
	if cacheKey == "" {
		return nil
	}
	if sig, ok := v.remoteCovers[cacheKey]; ok {
		return sig
	}
	sig := ui.NewSignal[*ui.Bitmap](nil)
	v.remoteCovers[cacheKey] = sig
	v.remoteOrder = append(v.remoteOrder, cacheKey)
	if len(v.remoteOrder) > 64 {
		delete(v.remoteCovers, v.remoteOrder[0])
		v.remoteOrder = v.remoteOrder[1:]
	}

	lookupTitle := m.CoverQuery
	if lookupTitle == "" {
		lookupTitle = m.Title
	}
	author, isbn, rawURL := m.Author, m.ISBN, m.CoverURL
	v.coversActive.Add(1)
	var img image.Image
	post := v.Context.Post
	v.jobs.Go(func() {
		defer v.coversActive.Add(-1)
		select {
		case v.coverSlots <- struct{}{}:
			defer func() { <-v.coverSlots }()
		case <-v.ctx.Done():
			return
		}
		raw, err := v.Client.ResolveBookCover(v.ctx, lookupTitle, author, isbn, rawURL)
		if err != nil || len(raw) == 0 || v.ctx.Err() != nil {
			return
		}
		cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
		if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 32000000/cfg.Height {
			return
		}
		decoded, _, err := image.Decode(bytes.NewReader(raw))
		if err != nil {
			return
		}
		if max(cfg.Width, cfg.Height) > 720 {
			ratio := 720 / float64(max(cfg.Width, cfg.Height))
			dst := image.NewRGBA(image.Rect(0, 0, max(1, int(float64(cfg.Width)*ratio)), max(1, int(float64(cfg.Height)*ratio))))
			draw.ApproxBiLinear.Scale(dst, dst.Bounds(), decoded, decoded.Bounds(), draw.Src, nil)
			decoded = dst
		}
		img = decoded
		post(func() {
			if v.ctx.Err() == nil && img != nil {
				sig.Set(ui.NewBitmap(img))
			}
		})
	})
	return sig
}

func (v *View) CoversLoading() bool { return v.coversActive.Load() > 0 }

func localToMag(b model.Book, cols []model.Collection) magBook {
	bookCopy := b
	cat := "古典文学"
	for _, cid := range b.Collections {
		for _, c := range cols {
			if c.ID == cid {
				cat = c.Name
				break
			}
		}
	}
	size := "EPUB"
	if len(b.Files) > 0 && b.Files[0].FileSize > 0 {
		kb := float64(b.Files[0].FileSize) / 1024
		if kb >= 1024 {
			size = fmt.Sprintf("%.1f MB", kb/1024)
		} else {
			size = fmt.Sprintf("%.0f KB", kb)
		}
	}
	year := "未读"
	score := "本地"
	if b.Progress != nil && percent(b) > 0 {
		year = fmt.Sprintf("已读 %.0f%%", percent(b))
	}
	subtitle := b.SortTitle
	if subtitle == "" {
		subtitle = "LOCAL BOOK"
	}
	editorNote := "已存入本地书库，可直接打开阅读、划线和记笔记。"
	desc := b.Description
	pullQuote := b.Description
	headline := b.Title
	switch b.Title {
	case "逍遥游":
		desc = "《庄子·内篇》开篇之作。从北冥之鱼化鹏南徙九万里，到蜩与学鸠、斥鴳之笑，层层展开小大之辩，最终归于“乘天地之正，而御六气之辩，以游无穷”的精神自由。"
		pullQuote = "北冥有鱼，其名为鲲。鲲之大，不知其几千里也。化而为鸟，其名为鹏。"
		editorNote = "已存入本地书库，点击即可直接阅读、划线或记笔记。"
	case "赤壁赋":
		desc = "苏轼谪居黄州期间泛舟赤壁所作名篇。借江水与明月的变与不变，在主客问答间化解人生须臾之悲，写尽旷达超然的心境。"
		pullQuote = "惟江上之清风，与山间之明月，耳得之而为声，目遇之而成色，取之无禁，用之不竭。"
		editorNote = "已存入本地书库，点击即可继续阅读或添加笔记。"
	default:
		if desc == "" {
			desc = editorNote
		}
	}
	return magBook{
		Key:         "local:" + b.ID,
		Title:       b.Title,
		Subtitle:    subtitle,
		Author:      by(b),
		ISBN:        b.ISBN,
		Category:    cat,
		Theme:       "solitude",
		Format:      primaryFormat(b),
		Year:        year,
		Size:        size,
		ReadTime:    "约 15 分钟",
		Score:       score,
		Badge:       "本地",
		Headline:    headline,
		EditorNote:  editorNote,
		Description: desc,
		PullQuote:   pullQuote,
		AmbientHex:  b.AmbientColor,
		Local:       &bookCopy,
	}
}

func sourceBookDisplayName(sb model.SourceBook) string {
	if name := strings.TrimSpace(sb.SourceName); name != "" {
		return name
	}
	if sb.SourceID == "" || sb.SourceID == zlibraryPluginID {
		return "Z-Library"
	}
	return sb.SourceID
}

func sourceToMag(sb model.SourceBook, idx int) magBook {
	copySB := sb
	srcName := sourceBookDisplayName(sb)
	palettes := [][2]string{
		{"#13294B", "#38BDF8"},
		{"#78351A", "#F59E0B"},
		{"#16433B", "#34D399"},
		{"#3F2359", "#C084FC"},
		{"#6B1F2E", "#FB7185"},
		{"#15314B", "#60A5FA"},
	}
	pair := palettes[idx%len(palettes)]
	fmtStr := strings.ToUpper(strings.TrimSpace(sb.Format))
	if fmtStr == "" {
		fmtStr = "EPUB"
	}
	author := strings.Join(sb.Authors, " · ")
	if author == "" {
		author = srcName
	}
	size := sb.WordCount
	if size == "" {
		size = fmtStr
	}
	score := sb.LatestChapter
	if score == "" {
		score = fmtStr
	}
	year := "推荐"
	cat := ""
	for _, t := range sb.Tags {
		if len(t) == 4 && t[0] >= '1' && t[0] <= '2' {
			year = t
		} else if cat == "" && !strings.Contains(t, "★") && !strings.Contains(t, "MB") && !strings.Contains(t, "KB") {
			cat = t
		}
	}
	if cat == "" {
		if sb.Channel == "webnovel" {
			cat = "网文"
		} else if srcName == "Z-Library" {
			cat = "Z-Library"
		} else {
			cat = "图书"
		}
	}
	desc := sb.Description
	if desc == "" {
		if srcName == "Z-Library" {
			desc = "来自 Z-Library 插件的实时推荐书目，支持一键下载入库并用原生 GPU 阅读器排版阅读。"
		} else {
			desc = fmt.Sprintf("来自 %s 的实时书目，支持下载或导入阅读。", srcName)
		}
	}
	badge := srcName
	subtitle := strings.ToUpper(srcName)
	if srcName == "Z-Library" {
		badge = "Z-Library 推荐"
		subtitle = "Z-LIBRARY EDITION"
	}
	keyPrefix := sb.SourceID
	if keyPrefix == "" {
		keyPrefix = "zlib"
	}
	return magBook{
		Key:         keyPrefix + ":" + sb.BookURL,
		Title:       sb.Title,
		Subtitle:    subtitle,
		Author:      author,
		ISBN:        sb.ISBN,
		Channel:     sb.Channel,
		Category:    cat,
		Format:      fmtStr,
		Year:        year,
		Size:        size,
		ReadTime:    year,
		Score:       score,
		Badge:       badge,
		Headline:    sb.Title,
		EditorNote:  desc,
		Description: desc,
		PullQuote:   desc,
		AmbientHex:  pair[0],
		AccentHex:   pair[1],
		CoverURL:    sb.CoverURL,
		SearchQuery: sb.Title,
		SourceName:  srcName,
		Source:      &copySB,
		Alts:        []model.SourceBook{copySB},
	}
}

func mergedToMag(mb model.MergedBook, idx int) magBook {
	m := sourceToMag(mb.Primary, idx)
	if len(mb.Sources) > 0 {
		m.Alts = slices.Clone(mb.Sources)
	}
	m.SourceName = sourceBookDisplayName(mb.Primary)
	if mb.Key != "" {
		m.Key = "merged:" + mb.Key
	}
	if len(m.Alts) > 1 {
		m.Badge = fmt.Sprintf("%s · %d 源", m.SourceName, len(m.Alts))
	}
	return m
}

// magCover renders a real photographic book cover (fetched via metasource / Z-Library /
// local EPUB cover) with instant procedural fallback while loading or offline.
func (v *View) magCover(m magBook, w, h, radius float32, interactive bool, fn func()) {
	sig := v.magCoverSignal(m)
	if sig != nil {
		ui.Dynamic(func() { v.drawMagJacket(m, w, h, radius, sig.Get(), interactive, fn) })
		return
	}
	v.drawMagJacket(m, w, h, radius, nil, interactive, fn)
}

func (v *View) drawMagJacket(m magBook, w, h, radius float32, bm *ui.Bitmap, interactive bool, fn func()) {
	rim := v.pal.Line
	var el ui.Element
	if interactive && fn != nil {
		el = action(m.Title, fn).Style(
			s.Width(w), s.Height(h), s.Radius(radius), s.NoShrink(true),
			s.BorderWidth(1), s.BorderColor(rim),
			s.Shadow(
				s.BoxShadow{Y: 8, Blur: 22, Spread: -4, Color: s.RGBA(0, 0, 0, .36)},
				s.BoxShadow{Y: 2, Blur: 6, Color: s.RGBA(0, 0, 0, .16)},
			),
			s.Hover(s.Translate(0, -3)),
		)
	} else {
		el = ui.Box().Style(
			s.Width(w), s.Height(h), s.Radius(radius), s.NoShrink(true),
			s.BorderWidth(1), s.BorderColor(rim),
			s.Shadow(
				s.BoxShadow{Y: 6, Blur: 16, Spread: -3, Color: s.RGBA(0, 0, 0, .28)},
				s.BoxShadow{Y: 1, Blur: 4, Color: s.RGBA(0, 0, 0, .12)},
			),
		)
	}
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		design.DrawEditorialJacket(p, r, m.coverArt(), bm, radius)
	})
}

func (v *View) openMagBook(m magBook) {
	if m.Local != nil {
		b := *m.Local
		v.detail = &b
		v.changed()
		return
	}
	copyM := m
	v.magDetail = &copyM
	v.magSearchHits = nil
	v.magSearching = false
	v.changed()
	if m.Source == nil && v.zlibLoggedIn && m.SearchQuery != "" {
		v.searchZLibraryForDetail(m.SearchQuery)
	}
}

func (v *View) magDetails(m magBook) {
	p := v.pal
	v.sheet(440, func() {
		ui.Row().Style(wide, middle).Children(func() {
			kicker("书籍详情", p.Muted)
			ui.Spacer()
			v.iconButton("关闭", "x", v.Back)
		})
		ui.Row().Style(wide, middle, s.Gap(16)).Children(func() {
			v.magCover(m, 96, 140, 4, false, nil)
			ui.Column().Style(grow, s.Gap(6)).Children(func() {
				kicker(m.Badge+"  ·  "+m.Category, p.AccentInk)
				txt(m.Title, 22, p.Ink).Style(wide, s.Font(design.Serif), s.FontWeight(s.Semibold))
				txt(m.Author, 13.5, p.Muted).Style(wide)
				txt(fmt.Sprintf("%s  ·  %s  ·  %s", m.Format, m.Size, m.Score), 12, p.Muted)
			})
		})
		if m.PullQuote != "" && m.PullQuote != m.Description {
			ui.Row().Style(wide, s.Padding(10, 0), s.Gap(12)).Children(func() {
				ui.Box().Style(s.Width(2.5), s.Height(40), s.Radius(2), s.Background(p.Accent))
				ui.Text("“"+m.PullQuote+"”").Style(grow, s.Font(design.Serif), s.FontSize(14.5), s.TextColor(p.Ink), s.LineHeight(1.6))
			})
		}
		if m.Description != "" {
			ui.Text(m.Description).Style(wide, s.FontSize(13.5), s.TextColor(p.Muted), s.LineHeight(1.68))
		}

		if len(m.Alts) > 1 {
			if m.isRemote() {
				sb := *m.Source
				busy := v.isAcquiring(sb.SourceID, sb.BookURL)
				label := "下载"
				if busy {
					label = "下载中…"
				}
				v.button(label, "download", true, func() {
					if !busy {
						v.acquireSourceBook(sb)
					}
				})
			}
			line(p)
			kicker(fmt.Sprintf("可用书源 (%d)", len(m.Alts)), p.Muted)
			ui.Column().Style(wide, s.Gap(8)).Children(func() {
				for _, alt := range m.Alts {
					a := alt
					busy := v.isAcquiring(a.SourceID, a.BookURL)
					btnLabel := "下载"
					if busy {
						btnLabel = "下载中…"
					}
					metaParts := make([]string, 0, 3)
					if f := strings.ToUpper(strings.TrimSpace(a.Format)); f != "" {
						metaParts = append(metaParts, f)
					}
					if w := strings.TrimSpace(a.WordCount); w != "" {
						metaParts = append(metaParts, w)
					}
					if ch := strings.TrimSpace(a.LatestChapter); ch != "" {
						metaParts = append(metaParts, ch)
					}
					ui.Row().Style(
						wide, s.Padding(10, 12), s.Radius(10), middle, s.Gap(10),
						s.Background(p.Layer), s.BorderWidth(1), s.BorderColor(p.Line),
					).Children(func() {
						ui.Column().Style(grow, s.Gap(2)).Children(func() {
							txt(sourceBookDisplayName(a), 13.5, p.Ink).Style(wide, s.FontWeight(s.Semibold))
							if len(metaParts) > 0 {
								txt(strings.Join(metaParts, "  ·  "), 11.5, p.Muted).Style(wide)
							}
						})
						v.compactButton(btnLabel, "download", true, func() {
							if !busy {
								v.acquireSourceBook(a)
							}
						})
					})
				}
			})
		} else if m.isRemote() {
			sb := *m.Source
			busy := v.isAcquiring(sb.SourceID, sb.BookURL)
			label := "下载"
			if busy {
				label = "下载中…"
			}
			v.button(label, "download", true, func() {
				if !busy {
					v.acquireSourceBook(sb)
				}
			})
		} else if v.zlibLoggedIn {
			v.button("在 Z-Library 中查找此书", "search", true, func() {
				v.searchZLibraryForDetail(m.SearchQuery)
			})
			if v.magSearching {
				txt("正在通过 Z-Library 插件检索可用版本…", 12.5, p.Muted)
			} else if len(v.magSearchHits) > 0 {
				line(p)
				kicker(fmt.Sprintf("Z-Library 可下载版本 (%d)", len(v.magSearchHits)), p.Muted)
				ui.Column().Style(wide, s.Gap(8)).Children(func() {
					for _, hit := range v.magSearchHits[:min(6, len(v.magSearchHits))] {
						h := hit
						busy := v.zlibAcquiring == h.BookURL
						btnLabel := "下载"
						if busy {
							btnLabel = "下载中…"
						}
						ui.Row().Style(wide, s.Padding(10, 0), middle, s.Gap(10)).Children(func() {
							ui.Column().Style(grow, s.Gap(2)).Children(func() {
								txt(h.Title, 13.5, p.Ink).Style(wide, s.Font(design.Serif), s.FontWeight(s.Semibold))
								txt(strings.Join(h.Authors, " · ")+"  ·  "+strings.ToUpper(h.Format)+"  "+h.WordCount, 11.5, p.Muted).Style(wide)
							})
							v.compactButton(btnLabel, "download", true, func() {
								if !busy {
									v.acquireZLibraryBook(h.BookURL, h.Title)
								}
							})
						})
						line(p)
					}
				})
			}
		} else {
			line(p)
			ui.Column().Style(wide, s.Gap(10)).Children(func() {
				kicker("Z-LIBRARY 插件已安装", p.AccentInk)
				ui.Text("登录你的 Z-Library 账号后，首页会自动同步个性化推荐与全站热榜，并支持一键下载 EPUB/PDF 直接入库阅读。").Style(wide, s.FontSize(12.5), s.TextColor(p.Muted), s.LineHeight(1.55))
				v.button("前往设置登录 Z-Library", "arrow-right", true, func() {
					v.magDetail = nil
					v.OpenSettings(0)
				})
			})
		}
	})
}
