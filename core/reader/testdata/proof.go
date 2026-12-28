// Print an original reading sample as SVG for visual regression reviews.
// Run with go run ./core/reader/testdata/proof.go -guides pure_paper_single
package main

import (
	"flag"
	"fmt"

	"github.com/heartleo/zlib/core/model"
	"github.com/heartleo/zlib/core/reader"
)

func main() {
	guides := flag.Bool("guides", false, "draw the optical margins")
	flag.Parse()
	p := reader.Preset(model.PresetClassicSerif)
	w, h := 840., 1080.
	p.FontSize, p.MarginHorizontal, p.MarginVertical, p.LineHeight, p.ParagraphSpacing = 25, 95, 86, 1.78, 18
	var c model.IRChapter
	add := func(kind model.IRBlockKind, t string) {
		c.Blocks = append(c.Blocks, model.IRBlock{Kind: kind, Text: t, Level: 1})
	}
	title := func(t string) { add(model.IRBlockHeading, t) }
	body := func(t string) { add(model.IRBlockParagraph, t) }
	switch flag.Arg(0) {
	case "pure_paper_single":
		title("听雨的窗")
		body("午后，雨落在旧城的瓦上。起初只听见一两声，像有人在很远的地方翻书；过了一会儿，满街的屋檐都响了。")
		body("靠窗的小桌上，摊着一本封面褪了色的笔记。扉页上用蓝墨水写着Noctua，底下另有一行细得几乎看不清的小字：“写给2026年的春天。”")
		body("我把窗推开一条缝。风带进来一点潮湿的草木气，纸页便轻轻地向上拱起，像一只停在岸边、忽然记起了水的船。")
		body("“再坐一会儿吧。”她说。窗台上，一杯茶还温着。")
		body("街对面，卖花的人把一排白瓷缸搬到檐下。几枝晚开的玉兰探出缸口，花瓣上盛着水，偶尔有一滴落下来，正好打在青石板的裂纹里。")
		body("书里夹着一片银杏叶。叶脉细细地分开，向四面伸去，仿佛一张旧时的街巷图。沿着其中一条小路，竟还能走回那年春天的院子。")
		body("那一页我读得很慢。等到最后一个句号落定，雨也恰好停了，窗外有一声清亮的鸟鸣。")
	case "true_night_dual":
		w, h = 1440, 940
		p.Surface, p.PageMode = model.SurfaceTrueNight, model.PageModeDual
		p.FontSize, p.LineHeight, p.MarginHorizontal, p.MarginVertical, p.ParagraphSpacing = 22, 1.8, 86, 74, 15
		title("夜航")
		body("船离开码头的时候，天还没有黑透。西边一抹薄薄的霞光，贴着远山的脊背，一直铺到河湾深处。")
		body("岸上的灯一盏一盏亮了起来。先是桥头的茶铺，然后是渡口，再远一些，有一户人家的窗子忽然明亮，照见了窗前一棵枝叶低垂的树。")
		body("我把行李放在舱里，独自到甲板上去。夜风吹过来，带着水草的清气。船舷外的浪花很小，一朵挨着一朵，仿佛有人在黑色的绸缎上，缝了一道细密的白边。")
		body("“还要走多久？”我问。")
		body("掌舵的人没有回头，只朝前面指了指。两山之间，有一颗星低低地悬着。那是我们要去的地方吗？我望了许久，才看清那是一盏灯。")
		body("小时候，每到夏夜，我们便把竹椅搬到河边。大人们摇着蒲扇说话，孩子们趴在石栏杆上，数过往的船。有的船满载着瓜果，有的船只载着一轮月亮。")
		body("那时候总以为，顺着水走下去，一定可以走到海边。至于海是什么样子，谁也没有见过。")
		body("如今我已在海边住了许多年。每逢夜深，听见潮声从窗外涌来，想起的却常常是这一段窄窄的河道，是晚饭后石阶上尚未散尽的一点暖意。")
		body("船拐过一道弯。远处传来几声犬吠，隔着水，听来格外清楚。有人从舱里走出来，轻轻地带上门，在我身边站了一会儿，又把一件外衣搭在了栏杆上。")
		body("我们都没有说话。月光从云的缝隙间漏下来，往水面上铺开一条银白的小路。小船沿着这条路，静静地向前走。")
		body("夜色渐深，两岸的灯火渐渐稀了。偶尔有一尾鱼跃出水面，水声很轻，回响却很长。")
		body("将近黎明，船终于靠了岸。我提着行李走上石阶，回头望去，河面已是一片浅淡的青灰色。那盏引我们走了一夜的灯，还在晨雾里微微地亮着。")
		body("我停了一步，等船慢慢地退到雾里，才沿着那条熟悉的小路往家走。")
	case "soft_ivory_vertical":
		w, h = 1100, 850
		p = reader.Preset(model.PresetVertical)
		p.FontSize, p.MarginHorizontal, p.MarginVertical, p.LineHeight, p.ParagraphSpacing = 26, 114, 86, 1.92, 11
		title("溪山小記")
		body("出南郭三里，有溪自山間來。循溪而上，兩岸多竹，石徑微濕，履之無聲。時雨初歇，林梢尚有餘滴。")
		body("過小橋，見茅屋數椽，倚松而立。窗下置一几，几上有書數卷，清風徐來，書葉自翻。")
		body("主人汲泉煮茶，笑謂余曰：「山中無事，惟聽水耳。」余乃坐石上，久之，始辨其聲。")
		body("水行沙間，細如私語。遇石則激，落深潭中，泠然若鳴玉。遠近相答，或斷或續，與松風相和。")
		body("日將暮，白雲生於谷底，漸沒山腰。歸途回首，但見一線炊煙，出萬綠中。")
		body("至橋頭，月已在水。因立良久，待溪上最後一聲晚鐘，隨風渡竹而去。")
		body("明日復來，橋邊落花滿地，溪流如昨，而前夜之月，不知何往。石上苔痕猶潤，半盞清茶，尚有松花香。")
	default:
		fmt.Fprintln(flag.CommandLine.Output(), "Choose pure_paper_single, true_night_dual or soft_ivory_vertical")
		return
	}
	pages := reader.LayoutChapter(&c, p, w, h, nil)
	if len(pages) != 1 {
		panic("proof no longer fits a single screen")
	}
	fmt.Print(reader.RenderPageSVG(pages[0], reader.SurfaceFor(p.Surface), p, *guides))
}
