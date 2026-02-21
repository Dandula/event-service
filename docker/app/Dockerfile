# Используем готовый образ Golang версии 1.26.0 как основу для нашего контейнера
FROM golang:1.26.0-alpine

# Ставим curl (и заодно корневые сертификаты, чтобы curl ходил по https)
RUN apk add --no-cache curl ca-certificates gcc musl-dev

# Установить migrate CLI для PostgreSQL
RUN go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest

# Копируем все файлы из текущей директории (вашего проекта) в корневую директорию контейнера
COPY . /app

# Устанавливаем рабочую директорию в корень контейнера
WORKDIR /app

# Собираем ваш Go-проект (компилируем) с помощью команды go build и файлом main.go
RUN go build ./cmd/app/main.go

# Указываем команду, которая будет выполняться при запуске контейнера
CMD ["./main"]

# Получаем аргумент APP_PORT, содержащий порт, на котором приложение будет принимать сетевые запросы
ARG APP_PORT=8080

# Открываем порт APP_PORT, чтобы контейнер мог принимать входящие сетевые запросы на этом порту
EXPOSE ${APP_PORT}
