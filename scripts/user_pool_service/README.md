Shared user-pool service with a built-in web management page.

Built-in management page:
- `GET /`
- `GET /admin`

Queue endpoints:
- `GET /users/count`
- `GET /users/pop`

Extra endpoints:
- `GET /healthz`
- `GET /users?limit=1000`
- `POST /users/import`
- `POST /users/replace`
- `POST /users/return`
- `DELETE /users`

Default queue file:
- `/opt/discord-user-pool/data/users.txt`

Import examples:

```bash
curl -X POST http://127.0.0.1:8080/users/import \
  -H 'Content-Type: application/json' \
  -d '{"users":["user_a","user_b"]}'
```

```bash
curl -X POST http://127.0.0.1:8080/users/replace \
  --data-binary $'user_a\nuser_b\nuser_c\n'
```

Delete selected users:

```bash
curl -X DELETE http://127.0.0.1:8080/users \
  -H 'Content-Type: application/json' \
  -d '{"users":["user_a","user_b"]}'
```

Clear the whole queue:

```bash
curl -X DELETE http://127.0.0.1:8080/users \
  -H 'Content-Type: application/json' \
  -d '{"all":true}'
```
