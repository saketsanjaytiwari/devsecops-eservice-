# DevSecOps-Based Cloud E-Service Prototype

A small demonstrative file-transfer e-service used to explore secure and scalable e-service delivery. The prototype supports chunked uploads, upload-status checks, file merging and download.

> **Scope note:** This is a local development baseline. It is not a production-ready service and is not yet deployed to a cloud provider. The current storage is a Docker volume; a later cloud deployment should replace it with private object storage and a managed database where a suitable free tier is available.

## Architecture (current local baseline)

Browser frontend → Go HTTP API → MySQL metadata database  
                                 ↘ Docker volume for uploaded file chunks and merged files

The Docker Compose setup runs the API and MySQL. The frontend is served separately (for example with VS Code Live Server at `http://localhost:5500`).

## Requirements

- Docker Desktop with Docker Compose
- A modern browser

## Run locally

1. Copy `.env.example` to `.env`.
2. Replace both example passwords in `.env` with strong, different values.
3. Start the services from this directory:

   ```bash
   docker compose up --build
   ```

4. Serve the `frontend` directory at `http://localhost:5500` (for example, VS Code Live Server).
5. Check API health at `http://localhost:8080/health`.
6. Open the frontend and upload a test file.

Stop services with `docker compose down`. To remove local database and upload data as well, use `docker compose down -v` (this permanently deletes the volumes).

## API endpoints

| Method | Endpoint | Purpose |
|---|---|---|
| GET | `/health` | Health check |
| GET | `/upload-status?uploadId=...` | Number of chunks recorded |
| POST | `/upload-chunk` | Store one multipart chunk |
| POST | `/merge-file` | Merge all chunks into a file |
| GET | `/download?uploadId=...` | Download a completed file |

## Security measures in this baseline

- Database credentials are supplied through environment variables, not source code.
- CORS is restricted to the configured frontend origin.
- Upload IDs and filenames are validated before use in filesystem paths.
- Chunk size and chunk-count limits are enforced.
- Chunk files are written with restrictive permissions and only recorded after a successful write.
- The API container runs as a non-root user.
- The API has a read-header timeout and a health endpoint.
- GitHub Actions runs formatting, dependency checks and Go tests/build.

## Known limitations — do not describe these as solved

- There is no user authentication or per-user authorization. Anyone who can reach the API may attempt to upload or download files if they know an upload ID.
- Local Docker-volume storage is not cloud object storage and may not provide durable storage in a cloud container platform.
- No TLS termination, malware scanning, file-content inspection, rate limiting, audit trail or production monitoring is configured here.
- Resume status returns a count and assumes chunks were uploaded sequentially; robust recovery should return the exact stored chunk indexes.
- The prototype has not yet been subjected to formal penetration testing or load testing.
- No cloud provider has been selected or deployed.

## DevSecOps workflow

The GitHub Actions workflow performs `gofmt` verification, dependency vulnerability scanning with `govulncheck`, and Go tests/build on pushes and pull requests. A passing CI workflow is evidence of automated checks, not proof that the application is secure.

## Repository contents

- `backend/` — Go API, module definition, SQL schema and Dockerfile
- `frontend/` — minimal browser interface
- `docker-compose.yml` — local API + MySQL environment
- `.github/workflows/ci.yml` — basic CI security/build workflow
- `.env.example` — required local environment variables (contains placeholders only)

## Thesis relationship

The file-transfer interface is a representative e-service scenario. The research focus remains the design and evaluation of a DevSecOps-based cloud architecture for secure and scalable e-service delivery. Cloud deployment, object storage integration, authentication, and measured security/performance evaluation are subsequent work and must be documented only after they are implemented and tested.
