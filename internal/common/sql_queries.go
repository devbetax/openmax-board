package common

// SQLQueries — запросы для PostgreSQL.
// В Python это атрибуты класса, в Go — константы.
const (
	SelectUserByTgID = `SELECT * FROM users WHERE telegram_id = $1`

	InsertUser = `
		INSERT INTO users
		(id, phone, telegram_id, firstname, lastname, username,
		 profileoptions, options, accountstatus, updatetime, lastseen)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
	`

	InsertUserData = `
		INSERT INTO user_data
		(phone, user_config, chat_config)
		VALUES ($1, $2, $3)
	`

	InsertDefaultFolder = `
		INSERT INTO user_folders
		(id, phone, title, sort_order)
		VALUES ('all.chat.folder', $1, 'Все', 0)
	`
)

