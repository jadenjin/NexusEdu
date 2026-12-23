module nexusedu/backend

go 1.24

require (
	github.com/gin-gonic/gin v1.10.0
	github.com/golang-jwt/jwt/v5 v5.2.1
	golang.org/x/crypto v0.32.0
	gorm.io/driver/mysql v1.5.7
	gorm.io/driver/postgres v1.5.11
	gorm.io/gorm v1.25.12
	nexusedu/paper-parser v0.0.0
)

replace nexusedu/paper-parser => ../paper-parser
