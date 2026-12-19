package main

import (
	"database/sql"
	"regexp"
	"strings"
)

// Rules apply to the immutable description only, never to a user edit.
// A conflicting or unknown merchant stays uncategorized.
type rule struct {
	name    string
	pattern *regexp.Regexp
}

func category(name, pattern string) rule {
	return rule{name, regexp.MustCompile("(^|[^а-яa-z0-9])(" + pattern + ")($|[^а-яa-z0-9])")}
}

var rules = []rule{
	category("Продукты", "продукты|продуктовый|пятерочк[аи]|pyaterochka|pyaterka|perekrestok|перекресток|магнит|magnit|вкусвилл|vkusvill|ашан|auchan|супермаркет|supermarket|дикси|diksi|lenta|лента|spar|самокат|samokat|metro cash|гипермаркет"),
	category("Кафе и рестораны", "кафе|кафейня|кофейня|ресторан[аы]?|кафетерий|столовая|додо пицца|dodo pizza|kfc|ростикс|rostics|burger king|бургер кинг|вкусно и точка|vkusno i tochka|coffee|cafe|restaurant|yandex eda|яндекс еда|пиццерия|пекарня|суши"),
	category("Автомобиль", "азс|azs|лукойл|lukoil|газпромнефть|gazpromneft|роснефть|rosneft|автосервис|автомойка|парковка|паркинг|автозапчасти|шиномонтаж|осаго|автодор|бензин"),
	category("Дом и ЖКХ", "жкх|жку|квартплата|коммунальные услуги|капремонт|капитальный ремонт|водоканал|электроэнергия|энергосбыт|мосэнергосбыт|аренда квартиры|квартплаты|тсж|управляющая компания"),
	category("Одежда и обувь", "одежда|обувь|спортмастер|sportmaster|lamoda|ламода|zara|ostin|o stin|befree|gloria jeans|uniqlo|henderson|kari|детская одежда"),
	category("Транспорт", "такси|taxi|taksi|yandex go|яндекс го|метрополитен|тройка|автобус|проезд|проездной|мосгортранс|общественный транспорт"),
	category("Здоровье", "аптека|аптеки|apteka|apteki|pharmacy|стоматология|клиника|инвитро|invitro|гемотест|медицинские услуги"),
	category("Связь и интернет", "мобильная связь|сотовая связь|оплата интернета|ростелеком|rostelecom|мегафон|megafon|билайн|beeline|мтс|tele2|т2"),
	category("Маркетплейсы", "ozon|озон|wildberries|вайлдберриз|яндекс маркет|yandex market|aliexpress"),
	category("Досуг", "кинотеатр|кинотеатры|киноафиша|театр|кинопоиск|kinopoisk|концерт|фитнес|боулинг|музей"),
	category("Путешествия", "авиабилет[ы]?|авиакомпания|отель|гостиница|hotel|аэрофлот|aeroflot|ржд|rzhd"),
	category("Образование", "обучение|образование|детский сад|школьное питание|оплата учебы|учебные курсы"),
	category("Комиссии", "комиссия за|комиссия банка|списание комиссии|плата за обслуживание"),
	category("Наличные", "выдача наличных|снятие наличных|внесение наличных|получение наличных"),
	category("Зарплата", "заработная плата|заработной платы|зарплата|зачисление зарплаты|зарплаты|выплата аванса|зарплатный проект|зачисление заработной платы|заработную плату|аванс по зарплате"),
	category("Проценты и кешбэк", "выплата процентов|начисление процентов|проценты по вкладу|кешбек|кэшбек|кешбэк|кэшбэк|cashback"),
	category("Страхование", "страховая премия|страховой взнос|страхование|страховка"),
	category("Кредиты", "погашение кредита|погашение задолженности|погашение по кредиту|платеж по кредиту|погашение основного долга|ипотека|ипотечный платеж"),
	category("Налоги", "оплата налогов|налог на имущество|транспортный налог|единый налоговый платеж|фнс"),
}

func classify(description string, amount int64) string {
	if amount == 0 {
		return ""
	}
	text := strings.Join(strings.Fields(strings.NewReplacer("ё", "е", "*", " ", "_", " ").Replace(strings.ToLower(description))), " ")
	var found string
	for _, r := range rules {
		if !r.pattern.MatchString(text) {
			continue
		}
		if r.name == "Комиссии" && amount < 0 {
			return r.name
		}
		if (r.name == "Зарплата" || r.name == "Проценты и кешбэк") && amount < 0 {
			continue
		}
		if found != "" {
			return ""
		}
		found = r.name
	}
	return found
}
func seedCategories(db *sql.DB) {
	tx, e := db.Begin()
	must(e)
	defer tx.Rollback()
	result, e := tx.Exec("INSERT OR IGNORE INTO schema_migrations(version) VALUES(3)")
	must(e)
	count, e := result.RowsAffected()
	must(e)
	if count > 0 {
		for _, r := range rules {
			_, e = tx.Exec("INSERT OR IGNORE INTO categories(name,normalized) VALUES(?,?)", r.name, strings.ToLower(r.name))
			must(e)
		}
	}
	if count > 0 {
		classifyExisting(tx)
	}
	must(tx.Commit())
}

// Keep suggestions separate from the user's saved choice (including NULL).
func suggest(tx *sql.Tx, id int64, description string, amount int64) {
	key := strings.ToLower(classify(description, amount))
	if key == "" {
		return
	}
	_, e := tx.Exec("INSERT INTO suggestions(operation_id,category_id) SELECT ?,id FROM categories WHERE normalized=?", id, key)
	must(e)
}
func classifyExisting(tx *sql.Tx) {
	rows, e := tx.Query("SELECT id,source_description,amount_kopecks FROM operations")
	must(e)
	defer rows.Close()
	for rows.Next() {
		var id, amount int64
		var text string
		must(rows.Scan(&id, &text, &amount))
		suggest(tx, id, text, amount)
	}
	must(rows.Err())
}
