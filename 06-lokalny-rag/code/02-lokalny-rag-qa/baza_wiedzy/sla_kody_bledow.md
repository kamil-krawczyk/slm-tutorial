# Procedury SLA i kody błędów

Kod błędu ERR-4092 oznacza wyczerpanie puli połączeń do bazy PostgreSQL. Procedura naprawcza: natychmiastowy restart puli PgBouncer i eskalacja do zespołu L2 w ciągu 15 minut.

Kod błędu ERR-4098 oznacza wygasły certyfikat TLS na bramie API. Odnowienie certyfikatu wykonuje skrypt renew-cert przez inżyniera dyżurnego.
