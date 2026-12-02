# Scope uji keamanan ARUS (lokal saja)

Hanya aplikasi ARUS milik sendiri di mesin dev. Port tidak ikut dicocokkan oleh `engine/scope.py` (hanya host): API :8080, web :5200.

## In scope
- localhost
- 127.0.0.1/32

## Out of scope
- *.erayadigital.co.id
- *.erayadigital.id
- accounts.google.com
- *.googleapis.com
- *.anthropic.com
