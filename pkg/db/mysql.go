package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"time"

	"github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/db/config"
	"github.com/CyberAgentHack/server-performance-tuning-2026-12/pkg/errcode"
	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	_ "github.com/go-sql-driver/mysql"
)

const (
	dbTimeZone = "Asia/Tokyo"
)

func NewMySQL(cfg *config.DBConfig) (*sql.DB, error) {
	if cfg.SecretsManagerDBConfig != nil {
		awsCfg, err := awsconfig.LoadDefaultConfig(context.Background(), awsconfig.WithRegion("ap-northeast-1"))
		if err != nil {
			return nil, errcode.New(err)
		}

		secret, err := secretsmanager.NewFromConfig(awsCfg).GetSecretValue(context.Background(), &secretsmanager.GetSecretValueInput{
			SecretId: aws.String(cfg.SecretsManagerDBConfig.SecretID),
		})
		if err != nil {
			return nil, errcode.New(err)
		}

		var rawDBCfg config.RawDBConfig
		err = json.Unmarshal([]byte(*secret.SecretString), &rawDBCfg)
		if err != nil {
			return nil, errcode.New(err)
		}

		cfg.RawDBConfig = &rawDBCfg
	}

	// time_zoneの指定はシングルクォート込みでescapeが必要
	// https://github.com/go-sql-driver/mysql/blob/5a8a207333b3cbdd6f50a31da2d448658343637e/README.md#system-variables
	tz := url.QueryEscape("'" + dbTimeZone + "'")

	// Aurora は require_secure_transport=ON のため TLS 必須。
	// コンテナに RDS の CA 証明書が無いため、暗号化はするが証明書検証は省略する。
	dsn := fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?parseTime=true&loc=Local&time_zone=%s&tls=skip-verify",
		cfg.RawDBConfig.Username,
		cfg.RawDBConfig.Password,
		cfg.RawDBConfig.Host,
		cfg.RawDBConfig.Port,
		cfg.RawDBConfig.DB,
		tz,
	)

	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, errcode.New(err)
	}

	// 接続数に上限を置く。無制限だと負荷時に Aurora の上限 (約 300) まで張り付き、
	// 他のタスクや管理用の接続まで締め出してしまう。
	db.SetMaxOpenConns(100)
	db.SetMaxIdleConns(50)
	db.SetConnMaxIdleTime(5 * time.Minute)

	if err := db.Ping(); err != nil {
		return nil, errcode.New(err)
	}

	return db, nil
}
