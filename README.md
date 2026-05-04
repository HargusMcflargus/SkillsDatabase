# SkillsDB

SkillsDB is a internal skill management and tracking platform designed to help teams visualize their collective proficiency and track growth over time.

## Project Introduction

The application allows users to:
- **Dashboard**: View top skills, proficiency distribution, and a timeline of version updates.
- **Skill Tracking**: Authenticated users can update their proficiency levels (1-5) for various skills.
- **Versioning**: Every update cycle creates a new snapshot, allowing teams to see how their skill set evolves.
- **User Profiles**: Manage basic information including display name, email, and password.
- **Historical Snapshots**: View the state of the dashboard at any specific point in the project's history.

### Tech Stack
- **Backend**: Go (Golang) using `net/http` for routing.
- **Database**: PostgreSQL with `pgx` driver.
- **Frontend**: Go `html/template` for server-side rendering, Tailwind CSS for styling, and Vanilla JavaScript for interactivity.
- **Authentication**: JWT (JSON Web Tokens) stored in browser LocalStorage.

---

## Environment Setup

The application uses environment variables for configuration. You can create a `.env` file in the root directory or set them in your shell environment.

### Required Variables

Create a file named `.env` in the root of the project and add the following:

```env
# Database connection string
DATABASE_URL=postgres://postgres:postgres@localhost:5432/skillsdb?sslmode=disable

# The port the server will listen on
PORT=8080

# Secret key used to sign JWT tokens (change this in production!)
JWT_SECRET=your-very-secure-secret-key
```

### Setup Steps

1. **Database**: Ensure you have a PostgreSQL instance running. You can create the `skillsdb` database manually, or the application will attempt to connect to the one specified in `DATABASE_URL`.
2. **Install Dependencies**:
   ```bash
   go mod download
   ```
3. **Run the Application**:
   ```bash
   go run .
   ```
   The application will automatically handle database migrations on startup.
4. **Access the UI**: Open your browser and navigate to `http://localhost:8080`.

## Directory Structure
- `/ui`: Contains Go HTML templates (`base.html` and pages).
- `/static`: Contains static assets like CSS and JavaScript.
- `main.go`: Entry point and HTTP handlers.
- `db.go`: Database connection and migration logic.
- `queries.go`: SQL query definitions.
- `types.go`: Shared data structures.
