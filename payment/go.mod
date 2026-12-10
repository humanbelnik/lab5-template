module payment-service

go 1.23

require github.com/lib/pq v1.10.9

require lab5/auth v0.0.0

require github.com/golang-jwt/jwt/v5 v5.3.0 // indirect

replace lab5/auth => ../auth
