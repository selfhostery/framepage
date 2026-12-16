package tmdbfake

// Credits of the fake movies. They are written so tests can check what
// matters: Christopher Nolan, Hans Zimmer, Emma Thomas, Lee Smith and Michael
// Caine are on two movies (one person, one row); Nolan has three jobs on
// Interstellar (director, screenplay, producer) and Miyazaki two on Spirited
// Away; Interstellar has 14 actors, more than a movie page shows; one crew
// member has no photo; crew come in TMDB's own order, not the order a page
// shows them in. Names and characters differ by language, like on TMDB.

type person struct {
	ID       int
	EN, RU   string
	Profile  string // "" = TMDB has no photo
	KnownFor string // TMDB department
}

type castCredit struct {
	P      person
	EN, RU string // the character
}

type crewCredit struct {
	P         person
	Dept, Job string
}

type credits struct {
	Cast []castCredit
	Crew []crewCredit
}

var (
	nolan      = person{525, "Christopher Nolan", "Кристофер Нолан", "/nolan.jpg", "Directing"}
	jNolan     = person{527, "Jonathan Nolan", "Джонатан Нолан", "/jonathan-nolan.jpg", "Writing"}
	thomas     = person{1111, "Emma Thomas", "Эмма Томас", "/emma-thomas.jpg", "Production"}
	obst       = person{1112, "Lynda Obst", "Линда Обст", "/obst.jpg", "Production"}
	tull       = person{1113, "Thomas Tull", "Томас Тулл", "/tull.jpg", "Production"}
	zimmer     = person{947, "Hans Zimmer", "Ханс Циммер", "/zimmer.jpg", "Sound"}
	hoytema    = person{1114, "Hoyte van Hoytema", "Хойте ван Хойтема", "/hoytema.jpg", "Camera"}
	pfister    = person{1115, "Wally Pfister", "Уолли Пфистер", "/pfister.jpg", "Camera"}
	smith      = person{1116, "Lee Smith", "Ли Смит", "/lee-smith.jpg", "Editing"}
	crowley    = person{1117, "Nathan Crowley", "Нэйтан Кроули", "/crowley.jpg", "Art"}
	zophres    = person{1118, "Mary Zophres", "Мэри Цофрес", "/zophres.jpg", "Costume & Make-Up"}
	franklin   = person{1119, "Paul Franklin", "Пол Франклин", "", "Visual Effects"} // no photo
	thorne     = person{1120, "Kip Thorne", "Кип Торн", "/thorne.jpg", "Production"}
	mcConaug   = person{10297, "Matthew McConaughey", "Мэттью МакКонахи", "/mcconaughey.jpg", "Acting"}
	hathaway   = person{1813, "Anne Hathaway", "Энн Хэтэуэй", "/hathaway.jpg", "Acting"}
	chastain   = person{72129, "Jessica Chastain", "Джессика Честейн", "/chastain.jpg", "Acting"}
	foy        = person{1267567, "Mackenzie Foy", "Маккензи Фой", "/foy.jpg", "Acting"}
	caine      = person{3895, "Michael Caine", "Майкл Кейн", "/caine.jpg", "Acting"}
	affleck    = person{12835, "Casey Affleck", "Кейси Аффлек", "/affleck.jpg", "Acting"}
	damon      = person{1892, "Matt Damon", "Мэтт Дэймон", "/damon.jpg", "Acting"}
	bentley    = person{6384, "Wes Bentley", "Уэс Бентли", "/bentley.jpg", "Acting"}
	gyasi      = person{59, "David Gyasi", "Дэвид Гьяси", "/gyasi.jpg", "Acting"}
	grace      = person{1121, "Topher Grace", "Тофер Грейс", "/grace.jpg", "Acting"}
	lithgow    = person{1122, "John Lithgow", "Джон Литгоу", "/lithgow.jpg", "Acting"}
	burstyn    = person{1123, "Ellen Burstyn", "Эллен Бёрстин", "/burstyn.jpg", "Acting"}
	irwin      = person{1124, "Bill Irwin", "Билл Ирвин", "/irwin.jpg", "Acting"}
	chalamet   = person{1190668, "Timothée Chalamet", "Тимоти Шаламе", "/chalamet.jpg", "Acting"}
	dicaprio   = person{6193, "Leonardo DiCaprio", "Леонардо ДиКаприо", "/dicaprio.jpg", "Acting"}
	gordonLev  = person{24045, "Joseph Gordon-Levitt", "Джозеф Гордон-Левитт", "/gordon-levitt.jpg", "Acting"}
	page       = person{27578, "Elliot Page", "Эллиот Пейдж", "/page.jpg", "Acting"}
	hardy      = person{2524, "Tom Hardy", "Том Харди", "/hardy.jpg", "Acting"}
	murphy     = person{2037, "Cillian Murphy", "Киллиан Мёрфи", "/murphy.jpg", "Acting"}
	villeneuve = person{137427, "Denis Villeneuve", "Дени Вильнёв", "/villeneuve.jpg", "Directing"}
	heisserer  = person{1125, "Eric Heisserer", "Эрик Хайссерер", "/heisserer.jpg", "Writing"}
	chiang     = person{1126, "Ted Chiang", "Тед Чан", "/chiang.jpg", "Writing"}
	adams      = person{9273, "Amy Adams", "Эми Адамс", "/adams.jpg", "Acting"}
	renner     = person{17604, "Jeremy Renner", "Джереми Реннер", "/renner.jpg", "Acting"}
	whitaker   = person{2178, "Forest Whitaker", "Форест Уитакер", "/whitaker.jpg", "Acting"}
	stuhlbarg  = person{1127, "Michael Stuhlbarg", "Майкл Стулбарг", "/stuhlbarg.jpg", "Acting"}
	tziMa      = person{1128, "Tzi Ma", "Цзи Ма", "/tzi-ma.jpg", "Acting"}
	johannsson = person{1129, "Jóhann Jóhannsson", "Йоханн Йоханнссон", "/johannsson.jpg", "Sound"}
	miyazaki   = person{608, "Hayao Miyazaki", "Хаяо Миядзаки", "/miyazaki.jpg", "Directing"}
	suzuki     = person{1130, "Toshio Suzuki", "Тосио Судзуки", "/suzuki.jpg", "Production"}
	hisaishi   = person{1131, "Joe Hisaishi", "Дзё Хисаиси", "/hisaishi.jpg", "Sound"}
	okui       = person{1132, "Atsushi Okui", "Ацуси Окуи", "/okui.jpg", "Camera"}
	seyama     = person{1133, "Takeshi Seyama", "Такэси Сэяма", "/seyama.jpg", "Editing"}
	hiiragi    = person{1134, "Rumi Hiiragi", "Руми Хиираги", "/hiiragi.jpg", "Acting"}
	irino      = person{1135, "Miyu Irino", "Мию Ирино", "/irino.jpg", "Acting"}
	natsuki    = person{1136, "Mari Natsuki", "Мари Нацуки", "/natsuki.jpg", "Acting"}
	bong       = person{21684, "Bong Joon-ho", "Пон Джун-хо", "/bong.jpg", "Directing"}
	hanJW      = person{1137, "Han Jin-won", "Хан Джин-вон", "/han-jin-won.jpg", "Writing"}
	kwak       = person{1138, "Kwak Sin-ae", "Квак Син-э", "/kwak.jpg", "Production"}
	jungJI     = person{1139, "Jung Jae-il", "Чон Джэ-иль", "/jung.jpg", "Sound"}
	hongKP     = person{1140, "Hong Kyung-pyo", "Хон Гён-пхё", "/hong.jpg", "Camera"}
	yangJM     = person{1141, "Yang Jin-mo", "Ян Джин-мо", "/yang.jpg", "Editing"}
	songKH     = person{20738, "Song Kang-ho", "Сон Кан-хо", "/song.jpg", "Acting"}
	leeSK      = person{1142, "Lee Sun-kyun", "Ли Сон-гюн", "/lee-sun-kyun.jpg", "Acting"}
	choYJ      = person{1143, "Cho Yeo-jeong", "Чо Ё-джон", "/cho.jpg", "Acting"}
	choiWS     = person{1144, "Choi Woo-shik", "Чхве У-щик", "/choi.jpg", "Acting"}
	parkSD     = person{1145, "Park So-dam", "Пак Со-дам", "/park.jpg", "Acting"}
)

// creditsOf has the credits of every movie in Movies.
var creditsOf = map[int]credits{
	157336: {
		Cast: []castCredit{
			{mcConaug, "Cooper", "Купер"}, {hathaway, "Brand", "Брэнд"}, {chastain, "Murph", "Мёрф"},
			{foy, "Young Murph", "Юная Мёрф"}, {caine, "Professor Brand", "Профессор Брэнд"},
			{affleck, "Tom (adult)", "Том (взрослый)"}, {damon, "Dr. Mann", "доктор Манн"}, {bentley, "Doyle", "Дойл"},
			{gyasi, "Romilly", "Ромилли"}, {grace, "Getty", "Гетти"}, {lithgow, "Donald", "Дональд"},
			{burstyn, "Murph (old)", "Мёрф (пожилая)"}, {irwin, "TARS (voice)", "ТАРС (озвучка)"},
			{chalamet, "Tom (teen)", "Том (подросток)"},
		},
		Crew: []crewCredit{
			{thomas, "Production", "Producer"}, {obst, "Production", "Producer"}, {tull, "Production", "Executive Producer"},
			{thorne, "Production", "Executive Producer"},
			{nolan, "Production", "Producer"}, {nolan, "Directing", "Director"},
			{nolan, "Writing", "Screenplay"}, {jNolan, "Writing", "Screenplay"},
			{zimmer, "Sound", "Original Music Composer"}, {hoytema, "Camera", "Director of Photography"},
			{smith, "Editing", "Editor"}, {crowley, "Art", "Production Design"},
			{zophres, "Costume & Make-Up", "Costume Design"}, {franklin, "Visual Effects", "Visual Effects Supervisor"},
		},
	},
	27205: {
		Cast: []castCredit{
			{dicaprio, "Cobb", "Кобб"}, {gordonLev, "Arthur", "Артур"}, {page, "Ariadne", "Ариадна"},
			{hardy, "Eames", "Имс"}, {murphy, "Robert Fischer", "Роберт Фишер"}, {caine, "Miles", "Майлз"},
		},
		Crew: []crewCredit{
			{thomas, "Production", "Producer"}, {tull, "Production", "Executive Producer"},
			{nolan, "Directing", "Director"}, {nolan, "Writing", "Screenplay"}, {nolan, "Production", "Producer"},
			{zimmer, "Sound", "Original Music Composer"}, {pfister, "Camera", "Director of Photography"},
			{smith, "Editing", "Editor"}, {crowley, "Art", "Production Design"},
		},
	},
	329865: {
		Cast: []castCredit{
			{adams, "Louise Banks", "Луиза Бэнкс"}, {renner, "Ian Donnelly", "Иэн Доннелли"},
			{whitaker, "Colonel Weber", "полковник Вебер"}, {stuhlbarg, "Agent Halpern", "агент Хэлперн"},
			{tziMa, "General Shang", "генерал Шан"},
		},
		Crew: []crewCredit{
			{villeneuve, "Directing", "Director"}, {heisserer, "Writing", "Screenplay"}, {chiang, "Writing", "Novel"},
			{johannsson, "Sound", "Original Music Composer"},
		},
	},
	129: {
		Cast: []castCredit{
			{hiiragi, "Chihiro (voice)", "Тихиро (озвучка)"}, {irino, "Haku (voice)", "Хаку (озвучка)"},
			{natsuki, "Yubaba (voice)", "Юбаба (озвучка)"},
		},
		Crew: []crewCredit{
			{suzuki, "Production", "Producer"}, {miyazaki, "Directing", "Director"}, {miyazaki, "Writing", "Screenplay"},
			{hisaishi, "Sound", "Original Music Composer"}, {okui, "Camera", "Director of Photography"},
			{seyama, "Editing", "Editor"},
		},
	},
	496243: {
		Cast: []castCredit{
			{songKH, "Kim Ki-taek", "Ким Ки-тхэк"}, {leeSK, "Park Dong-ik", "Пак Тон-ик"},
			{choYJ, "Park Yeon-kyo", "Пак Ён-гё"}, {choiWS, "Kim Ki-woo", "Ким Ки-у"}, {parkSD, "Kim Ki-jeong", "Ким Ки-джон"},
		},
		Crew: []crewCredit{
			{kwak, "Production", "Producer"}, {bong, "Directing", "Director"}, {bong, "Writing", "Screenplay"},
			{hanJW, "Writing", "Screenplay"}, {jungJI, "Sound", "Original Music Composer"},
			{hongKP, "Camera", "Director of Photography"}, {yangJM, "Editing", "Editor"},
		},
	},
}

// The names of people are the same in German as in English, like on TMDB.
func (p person) name(lang string) string {
	if lang == "ru-RU" {
		return p.RU
	}
	return p.EN
}

// germanCharacters are the characters TMDB has a German name for (by the
// English one); the others are the same in German.
var germanCharacters = map[string]string{
	"Young Murph": "Junge Murph", "Tom (adult)": "Tom (erwachsen)", "Murph (old)": "Murph (alt)",
	"TARS (voice)": "TARS (Stimme)", "Tom (teen)": "Tom (jugendlich)", "Colonel Weber": "Oberst Weber",
	"Chihiro (voice)": "Chihiro (Stimme)", "Haku (voice)": "Haku (Stimme)", "Yubaba (voice)": "Yubaba (Stimme)",
	"Narrator": "Erzähler", "Scarecrow": "Scarecrow",
}

// character is a character's name in lang.
func character(en, ru, lang string) string {
	switch lang {
	case "ru-RU":
		return ru
	case "de-DE":
		if de, ok := germanCharacters[en]; ok {
			return de
		}
	}
	return en
}

// creditsJSON is the "credits" object of a movie answer in lang ("ru-RU"/"en-US"/"de-DE").
func creditsJSON(movieID int, lang string) map[string]any {
	c := creditsOf[movieID]
	cast := []map[string]any{}
	for i, a := range c.Cast {
		cast = append(cast, map[string]any{
			"id": a.P.ID, "name": a.P.name(lang), "character": character(a.EN, a.RU, lang), "order": i,
			"profile_path": nullable(a.P.Profile), "known_for_department": a.P.KnownFor,
		})
	}
	crew := []map[string]any{}
	for _, m := range c.Crew {
		crew = append(crew, map[string]any{
			"id": m.P.ID, "name": m.P.name(lang), "department": m.Dept, "job": m.Job,
			"profile_path": nullable(m.P.Profile), "known_for_department": m.P.KnownFor,
		})
	}
	return map[string]any{"cast": cast, "crew": crew}
}
