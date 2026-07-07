# MatchSC — Matching Técnico × Mercado Catarinense

> Plataforma que cruza oferta de cursos técnicos (SENAI, IF-SC, MEC) com
> demanda real do mercado de trabalho em Santa Catarina.

## Arquitetura

```
matchsc/
├── cmd/api/main.go              # Entry point, roteamento, DI
├── internal/
│   ├── models/models.go         # Structs: Job, Course, MatchReport
│   ├── repository/              # Acesso ao banco (postgres + mocks)
│   │   ├── db.go                # Conexão + auto-migration
│   │   ├── job_repository.go
│   │   ├── course_repository.go
│   │   └── match_repository.go
│   ├── services/                # Lógica de negócio
│   │   ├── match_service.go     # Algoritmo oferta×demanda
│   │   └── services.go          # Job + Course services
│   ├── crawler/
│   │   └── crawler.go           # Scraper (Indeed, Catho, Vagas.com)
│   └── handlers/
│       └── handlers.go          # Handlers HTTP (chi router)
├── docker-compose.yml
├── Dockerfile
└── go.mod
```

## Stack

| Camada      | Tecnologia                         |
|-------------|-----------------------------------|
| Backend     | Go 1.22 + chi router              |
| Banco       | PostgreSQL 16                     |
| Crawler     | Colly v2 (HTML scraping)          |
| Scheduler   | robfig/cron (a cada 6h)           |
| Infra       | Docker Compose                    |
| Frontend    | React + Vite (próximo passo)      |

## API Endpoints

```
GET  /api/v1/health
GET  /api/v1/jobs?city=Joinville&tech_area=Automação+Industrial
GET  /api/v1/jobs/stats/cities
GET  /api/v1/jobs/stats/areas
GET  /api/v1/courses?city=Blumenau
GET  /api/v1/courses/employability
GET  /api/v1/matches/demand-gap
GET  /api/v1/matches/top-opportunities
GET  /api/v1/matches/city/Joinville
POST /api/v1/crawler/run
GET  /api/v1/crawler/status
```

## Rodando localmente

### Com Docker (recomendado)
```bash
docker compose up --build
# API em: http://localhost:8080
```

### Sem Docker (mock mode — sem banco)
```bash
go run ./cmd/api
# Roda com dados mockados, sem PostgreSQL
```

## Algoritmo de DemandScore

```
ratio = vagas_abertas / formandos_por_ano
score = ratio * 50  (normalizado 0–100)

score >= 70  → "shortage"  (falta mão de obra)
score 40–70 → "balanced"  (equilíbrio)
score < 40  → "surplus"   (excesso de formados)
```

## Fontes de Dados

| Fonte        | Tipo          | Frequência   |
|-------------|--------------|-------------|
| Indeed BR   | Scraping      | 6h           |
| Catho       | Scraping      | 6h           |
| Vagas.com   | Scraping      | 6h           |
| SENAI       | Scraping      | Diária       |
| IF-SC       | Scraping      | Diária       |
| MEC e-MEC   | API pública   | Semanal      |
| CAGED/RAIS  | API gov.br    | Mensal       |

## Próximos passos

- [ ] Frontend React com mapa de calor SC
- [ ] Integração CAGED via API gov.br  
- [ ] Scraper SENAI SC (portal.sc.senai.br)
- [ ] Auth JWT para acesso de escolas/empresas
- [ ] Webhook de alertas (vaga nova na área X)
- [ ] Modelo de assinatura (escola paga por dashboard)
