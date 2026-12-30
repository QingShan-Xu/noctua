package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/heartleo/zlib/apps/client/design"
	"github.com/heartleo/zlib/core/format"
	"github.com/heartleo/zlib/core/library"
	"github.com/heartleo/zlib/core/model"
	"github.com/heartleo/zlib/core/plugin"
	"github.com/heartleo/zlib/core/service"
	noctuaplugins "github.com/heartleo/zlib/plugins/noctua"
)

// These classical texts are in the public domain. No account, sample reading
// activity or remote catalog is needed to open, index or annotate them.
const wander = `北冥有鱼，其名为鲲。鲲之大，不知其几千里也。化而为鸟，其名为鹏。鹏之背，不知其几千里也。怒而飞，其翼若垂天之云。是鸟也，海运则将徙于南冥。南冥者，天池也。
《齐谐》者，志怪者也。《谐》之言曰：“鹏之徙于南冥也，水击三千里，抟扶摇而上者九万里，去以六月息者也。”野马也，尘埃也，生物之以息相吹也。天之苍苍，其正色邪？其远而无所至极邪？其视下也，亦若是则已矣。
且夫水之积也不厚，则其负大舟也无力。覆杯水于坳堂之上，则芥为之舟，置杯焉则胶，水浅而舟大也。风之积也不厚，则其负大翼也无力。故九万里，则风斯在下矣，而后乃今培风。背负青天，而莫之夭阏者，而后乃今将图南。
蜩与学鸠笑之曰：“我决起而飞，抢榆枋而止，时则不至，而控于地而已矣，奚以之九万里而南为？”适莽苍者，三餐而反，腹犹果然。适百里者，宿舂粮。适千里者，三月聚粮。之二虫又何知！
小知不及大知，小年不及大年。奚以知其然也？朝菌不知晦朔，蟪蛄不知春秋，此小年也。楚之南有冥灵者，以五百岁为春，五百岁为秋。上古有大椿者，以八千岁为春，八千岁为秋，此大年也。而彭祖乃今以久特闻，众人匹之，不亦悲乎！
汤之问棘也是已。穷发之北有冥海者，天池也。有鱼焉，其广数千里，未有知其修者，其名为鲲。有鸟焉，其名为鹏，背若泰山，翼若垂天之云，抟扶摇羊角而上者九万里，绝云气，负青天，然后图南，且适南冥也。
斥鴳笑之曰：“彼且奚适也？我腾跃而上，不过数仞而下，翱翔蓬蒿之间，此亦飞之至也。而彼且奚适也？”此小大之辩也。
故夫知效一官、行比一乡、德合一君、而征一国者，其自视也亦若此矣。而宋荣子犹然笑之。且举世誉之而不加劝，举世非之而不加沮，定乎内外之分，辩乎荣辱之境，斯已矣。彼其于世，未数数然也。虽然，犹有未树也。
夫列子御风而行，泠然善也，旬有五日而后反。彼于致福者，未数数然也。此虽免乎行，犹有所待者也。若夫乘天地之正，而御六气之辩，以游无穷者，彼且恶乎待哉！故曰，至人无己，神人无功，圣人无名。
尧让天下于许由，曰：“日月出矣，而爝火不息，其于光也，不亦难乎！时雨降矣，而犹浸灌，其于泽也，不亦劳乎！夫子立而天下治，而我犹尸之，吾自视缺然，请致天下。”
许由曰：“子治天下，天下既已治也。而我犹代子，吾将为名乎？名者，实之宾也。吾将为宾乎？鹪鹩巢于深林，不过一枝。偃鼠饮河，不过满腹。归休乎君，予无所用天下为！庖人虽不治庖，尸祝不越樽俎而代之矣。”
肩吾问于连叔曰：“吾闻言于接舆，大而无当，往而不反。吾惊怖其言，犹河汉而无极也，大有径庭，不近人情焉。”
连叔曰：“其言谓何哉？”曰：“藐姑射之山，有神人居焉。肌肤若冰雪，淖约若处子。不食五谷，吸风饮露。乘云气，御飞龙，而游乎四海之外。其神凝，使物不疵疠而年谷熟。吾以是狂而不信也。”
连叔曰：“然。瞽者无以与乎文章之观，聋者无以与乎钟鼓之声。岂唯形骸有聋盲哉？夫知亦有之！是其言也，犹时女也。之人也，之德也，将旁礴万物以为一，世蕲乎乱，孰弊弊焉以天下为事！之人也，物莫之伤，大浸稽天而不溺，大旱金石流、土山焦而不热。是其尘垢秕糠，将犹陶铸尧舜者也，孰肯以物为事！”
宋人资章甫而适诸越，越人断发文身，无所用之。尧治天下之民，平海内之政，往见四子藐姑射之山，汾水之阳，窅然丧其天下焉。
惠子谓庄子曰：“魏王贻我大瓠之种，我树之成而实五石。以盛水浆，其坚不能自举也。剖之以为瓢，则瓠落无所容。非不呺然大也，吾为其无用而掊之。”
庄子曰：“夫子固拙于用大矣。宋人有善为不龟手之药者，世世以洴澼絖为事。客闻之，请买其方百金。聚族而谋曰：‘我世世为洴澼絖，不过数金，今一朝而鬻技百金，请与之。’客得之，以说吴王。越有难，吴王使之将，冬与越人水战，大败越人，裂地而封之。能不龟手一也，或以封，或不免于洴澼絖，则所用之异也。今子有五石之瓠，何不虑以为大樽而浮乎江湖，而忧其瓠落无所容？则夫子犹有蓬之心也夫！”
惠子谓庄子曰：“吾有大树，人谓之樗。其大本拥肿而不中绳墨，其小枝卷曲而不中规矩，立之涂，匠者不顾。今子之言，大而无用，众所同去也。”
庄子曰：“子独不见狸狌乎？卑身而伏，以候敖者。东西跳梁，不辟高下。中于机辟，死于罔罟。今夫斄牛，其大若垂天之云。此能为大矣，而不能执鼠。今子有大树，患其无用，何不树之于无何有之乡，广莫之野，彷徨乎无为其侧，逍遥乎寝卧其下。不夭斤斧，物无害者，无所可用，安所困苦哉！”`

const cliff = `壬戌之秋，七月既望，苏子与客泛舟游于赤壁之下。清风徐来，水波不兴。举酒属客，诵明月之诗，歌窈窕之章。少焉，月出于东山之上，徘徊于斗牛之间。白露横江，水光接天。纵一苇之所如，凌万顷之茫然。浩浩乎如冯虚御风，而不知其所止。飘飘乎如遗世独立，羽化而登仙。
于是饮酒乐甚，扣舷而歌之。歌曰：“桂棹兮兰桨，击空明兮溯流光。渺渺兮予怀，望美人兮天一方。”客有吹洞箫者，倚歌而和之。其声呜呜然，如怨如慕，如泣如诉。余音袅袅，不绝如缕。舞幽壑之潜蛟，泣孤舟之嫠妇。
苏子愀然，正襟危坐而问客曰：“何为其然也？”
客曰：“月明星稀，乌鹊南飞，此非曹孟德之诗乎？西望夏口，东望武昌，山川相缪，郁乎苍苍，此非孟德之困于周郎者乎？方其破荆州，下江陵，顺流而东也，舳舻千里，旌旗蔽空，酾酒临江，横槊赋诗，固一世之雄也，而今安在哉？况吾与子渔樵于江渚之上，侣鱼虾而友麋鹿，驾一叶之扁舟，举匏樽以相属。寄蜉蝣于天地，渺沧海之一粟。哀吾生之须臾，羡长江之无穷。挟飞仙以遨游，抱明月而长终。知不可乎骤得，托遗响于悲风。”
苏子曰：“客亦知夫水与月乎？逝者如斯，而未尝往也。盈虚者如彼，而卒莫消长也。盖将自其变者而观之，则天地曾不能以一瞬。自其不变者而观之，则物与我皆无尽也，而又何羡乎？且夫天地之间，物各有主，苟非吾之所有，虽一毫而莫取。惟江上之清风，与山间之明月，耳得之而为声，目遇之而成色，取之无禁，用之不竭，是造物者之无尽藏也，而吾与子之所共适。”
客喜而笑，洗盏更酌。肴核既尽，杯盘狼籍。相与枕藉乎舟中，不知东方之既白。`

func Seed(a *service.App, dir string) error {
	existing, err := a.Store.ListBooks(library.BookFilter{Limit: 1})
	if err != nil || len(existing) != 0 {
		return err
	}
	work, err := os.MkdirTemp(dir, "edition-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	var imported []string
	for i, book := range []struct{ title, author, english, text string }{
		{"逍遥游", "庄子", "FREE AND EASY WANDERING", wander},
		{"赤壁赋", "东坡居士", "ODE TO THE RED CLIFF", cliff},
	} {
		cover, err := design.Jacket(book.title, book.author, book.english, i == 1)
		if err != nil {
			return err
		}
		ch := model.IRChapter{Title: book.title, Blocks: []model.IRBlock{{Kind: model.IRBlockHeading, Level: 1, Text: book.title}}}
		for line := range strings.SplitSeq(book.text, "\n") {
			ch.Blocks = append(ch.Blocks, model.IRBlock{Kind: model.IRBlockParagraph, Text: line})
		}
		ir := model.BookIR{Title: book.title, Authors: []string{book.author}, Language: "zh", CoverData: cover, CoverMediaType: "image/png", Chapters: []model.IRChapter{ch}}
		file := filepath.Join(work, book.title+".epub")
		if err := format.WriteEPUB(&ir, file); err != nil {
			return err
		}
		b, err := a.ImportFile(context.Background(), file)
		if err != nil {
			return err
		}
		b.Description = strings.SplitN(book.text, "。", 2)[0] + "。"
		b.SortTitle = book.english
		if err = a.Store.SaveBook(b); err != nil {
			return err
		}
		imported = append(imported, b.ID)
	}
	col := model.Collection{Name: "古典散文"}
	if err := a.Store.SaveCollection(&col); err == nil {
		for _, id := range imported {
			_ = a.Store.AddToCollection(id, col.ID)
		}
	}
	return nil
}

// EnsureBundledPlugins installs or upgrades every embedded official plugin
// (Z-Library and built-in public chart discovery plugins) while preserving
// existing user data, encrypted secrets, visibility flags, and chart weights.
func EnsureBundledPlugins(a *service.App, dir string) error {
	for _, bp := range noctuaplugins.Bundled {
		if err := ensureBundledPlugin(a, dir, bp); err != nil {
			return err
		}
	}
	return nil
}

// EnsureBundledPlugin installs or upgrades a single embedded official plugin by ID.
func EnsureBundledPlugin(a *service.App, dir, id string) error {
	for _, bp := range noctuaplugins.Bundled {
		if bp.ID == id {
			return ensureBundledPlugin(a, dir, bp)
		}
	}
	return os.ErrNotExist
}

func ensureBundledPlugin(a *service.App, dir string, bp noctuaplugins.BundledPlugin) error {
	tmp, err := os.MkdirTemp(dir, "bundled-"+bp.Dir+"-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	for _, name := range bp.Files {
		raw, err := bp.FS.ReadFile(bp.Dir + "/" + name)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(tmp, name), raw, 0600); err != nil {
			return err
		}
	}
	hash, err := plugin.DirectorySHA256(tmp)
	if err != nil {
		return err
	}

	var bundledManifest struct {
		Version string `json:"version"`
		SHA256  string `json:"sha256"`
	}
	if rawManifest, err := os.ReadFile(filepath.Join(tmp, "plugin.json")); err == nil {
		_ = json.Unmarshal(rawManifest, &bundledManifest)
	}

	if existing, err := a.Plugins.Get(bp.ID); err == nil {
		// Already up to date with the bundled manifest.
		if strings.EqualFold(existing.Manifest.SHA256, bundledManifest.SHA256) &&
			existing.Manifest.Version == bundledManifest.Version {
			return nil
		}
		// Upgrade bundled plugin in-place while preserving data/, encrypted secrets, and user preferences.
		prevEnabled := existing.Enabled
		prevShow := existing.ShowOnHome
		prevWeight := existing.ChartWeight
		backupDir, err := os.MkdirTemp(dir, bp.Dir+"-data-bak-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(backupDir)
		pluginRoot := filepath.Join(dir, "plugins", bp.ID)
		dataDir := filepath.Join(pluginRoot, "data")
		secretsPath := filepath.Join(pluginRoot, ".secrets.enc")
		var savedSecrets []byte
		if raw, rerr := os.ReadFile(secretsPath); rerr == nil {
			savedSecrets = raw
		}
		if entries, err := os.ReadDir(dataDir); err == nil {
			for _, ent := range entries {
				if ent.Type().IsRegular() {
					if raw, rerr := os.ReadFile(filepath.Join(dataDir, ent.Name())); rerr == nil {
						_ = os.WriteFile(filepath.Join(backupDir, ent.Name()), raw, 0600)
					}
				}
			}
		}
		if err := a.UninstallPlugin(bp.ID); err != nil {
			return err
		}
		if _, err := a.InstallPlugin(context.Background(), plugin.InstallRequest{Path: tmp, SHA256: hash}); err != nil {
			return err
		}
		if len(savedSecrets) > 0 {
			_ = os.WriteFile(secretsPath, savedSecrets, 0600)
		}
		if entries, err := os.ReadDir(backupDir); err == nil {
			for _, ent := range entries {
				if ent.Type().IsRegular() {
					if raw, rerr := os.ReadFile(filepath.Join(backupDir, ent.Name())); rerr == nil {
						_ = os.WriteFile(filepath.Join(dataDir, ent.Name()), raw, 0600)
					}
				}
			}
		}
		if !prevEnabled {
			_, _ = a.SetPluginEnabled(bp.ID, false)
		}
		if !prevShow {
			_, _ = a.SetPluginShowOnHome(bp.ID, false)
		}
		if prevWeight > 0 {
			_, _ = a.SetPluginChartWeight(bp.ID, prevWeight)
		}
		return nil
	}

	_, err = a.InstallPlugin(context.Background(), plugin.InstallRequest{Path: tmp, SHA256: hash})
	return err
}
