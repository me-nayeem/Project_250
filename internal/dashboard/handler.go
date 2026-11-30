package dashboard

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"study-tracker/internal/apperr"
	"study-tracker/internal/db"
	"study-tracker/internal/httpx"
)

type Topic struct {
	ID string `json:"id"`
}

type Chapter struct {
	ID                 string  `json:"id"`
	PaperID            string  `json:"paperId"`
	Name               string  `json:"name"`
	Order              int     `json:"order"`
	ExamWeight         float64 `json:"examWeight"`
	MasteryPassPercent int     `json:"masteryPassPercent"`
	IsFreePreview      bool    `json:"isFreePreview"`
	IsArchived         bool    `json:"isArchived"`
	Topics             []Topic `json:"topics"`
}

type Paper struct {
	ID         string    `json:"id"`
	SubjectID  string    `json:"subjectId"`
	Name       string    `json:"name"`
	Order      int       `json:"order"`
	IsArchived bool      `json:"isArchived"`
	Chapters   []Chapter `json:"chapters"`
}

type Subject struct {
	ID         string  `json:"id"`
	TrackID    string  `json:"trackId"`
	Name       string  `json:"name"`
	Order      int     `json:"order"`
	IsArchived bool    `json:"isArchived"`
	Papers     []Paper `json:"papers"`
}

type Track struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Level      string     `json:"level"`
	Group      string     `json:"group"`
	BatchYear  int        `json:"batchYear"`
	ExamDate   *time.Time `json:"examDate"`
	IsArchived bool       `json:"isArchived"`
	CreatedAt  time.Time  `json:"createdAt"`
	Subjects   []Subject  `json:"subjects"`
}

type TopicProgress struct {
	TopicID     string `json:"topicId"`
	ReadDone    bool   `json:"readDone"`
	LectureDone bool   `json:"lectureDone"`
	SolvedDone  bool   `json:"solvedDone"`
}

type ChapterMastery struct {
	ChapterID        string     `json:"chapterId"`
	Status           string     `json:"status"`
	MarkedCompleteAt *time.Time `json:"markedCompleteAt"`
	MasteredAt       *time.Time `json:"masteredAt"`
}

type Data struct {
	Track            *Track           `json:"track"`
	TopicProgress    []TopicProgress  `json:"topicProgress"`
	ChapterMasteries []ChapterMastery `json:"chapterMasteries"`
}

type Handler struct {
	pool *pgxpool.Pool
}

func NewHandler(pool *pgxpool.Pool) *Handler { return &Handler{pool: pool} }

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /student/dashboard", h.get)
}

type response struct {
	Success bool `json:"success"`
	Data
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	trackID := strings.TrimSpace(r.URL.Query().Get("trackId"))
	studentID := strings.TrimSpace(r.URL.Query().Get("studentId"))
	if trackID == "" {
		httpx.WriteError(w, apperr.BadRequest("trackId is required."))
		return
	}
	data, err := Load(r.Context(), h.pool, trackID, studentID)
	if err != nil {
		httpx.WriteError(w, apperr.FromDB(err, "dashboard"))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, response{Success: true, Data: data})
}

func Load(ctx context.Context, q db.DBTX, trackID, studentID string) (Data, error) {
	data := Data{TopicProgress: []TopicProgress{}, ChapterMasteries: []ChapterMastery{}}

	track, err := loadTrack(ctx, q, trackID)
	if err != nil || track == nil {
		return data, err
	}
	data.Track = track

	subjects, err := loadSubjects(ctx, q, trackID)
	if err != nil {
		return data, err
	}
	papers, err := loadPapers(ctx, q, trackID)
	if err != nil {
		return data, err
	}
	chapters, err := loadChapters(ctx, q, trackID)
	if err != nil {
		return data, err
	}
	topicsByChapter, topicIDs, err := loadTopics(ctx, q, trackID)
	if err != nil {
		return data, err
	}

	chaptersByPaper := make(map[string][]Chapter)
	chapterIDs := make([]string, 0, len(chapters))
	for _, c := range chapters {
		c.Topics = topicsByChapter[c.ID]
		if c.Topics == nil {
			c.Topics = []Topic{}
		}
		chaptersByPaper[c.PaperID] = append(chaptersByPaper[c.PaperID], c)
	}
	papersBySubject := make(map[string][]Paper)
	for _, p := range papers {
		p.Chapters = chaptersByPaper[p.ID]
		if p.Chapters == nil {
			p.Chapters = []Chapter{}
		}
		for _, c := range p.Chapters {
			chapterIDs = append(chapterIDs, c.ID)
		}
		papersBySubject[p.SubjectID] = append(papersBySubject[p.SubjectID], p)
	}
	track.Subjects = make([]Subject, 0, len(subjects))
	for _, s := range subjects {
		s.Papers = papersBySubject[s.ID]
		if s.Papers == nil {
			s.Papers = []Paper{}
		}
		track.Subjects = append(track.Subjects, s)
	}

	if studentID == "" {
		return data, nil
	}
	if len(topicIDs) > 0 {
		if data.TopicProgress, err = loadTopicProgress(ctx, q, studentID, topicIDs); err != nil {
			return data, err
		}
	}
	if len(chapterIDs) > 0 {
		if data.ChapterMasteries, err = loadChapterMasteries(ctx, q, studentID, chapterIDs); err != nil {
			return data, err
		}
	}
	return data, nil
}

func loadTrack(ctx context.Context, q db.DBTX, trackID string) (*Track, error) {
	t := &Track{}
	err := q.QueryRow(ctx, `
		SELECT "id", "name", "level"::text, "group"::text, "batchYear", "examDate", "isArchived", "createdAt"
		FROM "Track" WHERE "id" = $1`, trackID).
		Scan(&t.ID, &t.Name, &t.Level, &t.Group, &t.BatchYear, &t.ExamDate, &t.IsArchived, &t.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load track: %w", err)
	}
	return t, nil
}

func loadSubjects(ctx context.Context, q db.DBTX, trackID string) ([]Subject, error) {
	rows, err := q.Query(ctx, `
		SELECT s."id", s."trackId", s."name", s."order", s."isArchived"
		FROM "Subject" s
		WHERE s."trackId" = $1 AND s."isArchived" = false
		ORDER BY s."order" ASC, s."id" ASC`, trackID)
	if err != nil {
		return nil, fmt.Errorf("load subjects: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Subject, error) {
		var s Subject
		err := row.Scan(&s.ID, &s.TrackID, &s.Name, &s.Order, &s.IsArchived)
		return s, err
	})
}

func loadPapers(ctx context.Context, q db.DBTX, trackID string) ([]Paper, error) {
	rows, err := q.Query(ctx, `
		SELECT p."id", p."subjectId", p."name", p."order", p."isArchived"
		FROM "Paper" p
		JOIN "Subject" s ON s."id" = p."subjectId"
		WHERE s."trackId" = $1 AND s."isArchived" = false AND p."isArchived" = false
		ORDER BY p."order" ASC, p."id" ASC`, trackID)
	if err != nil {
		return nil, fmt.Errorf("load papers: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Paper, error) {
		var p Paper
		err := row.Scan(&p.ID, &p.SubjectID, &p.Name, &p.Order, &p.IsArchived)
		return p, err
	})
}

func loadChapters(ctx context.Context, q db.DBTX, trackID string) ([]Chapter, error) {
	rows, err := q.Query(ctx, `
		SELECT c."id", c."paperId", c."name", c."order", c."examWeight", c."masteryPassPercent",
		       c."isFreePreview", c."isArchived"
		FROM "Chapter" c
		JOIN "Paper" p ON p."id" = c."paperId"
		JOIN "Subject" s ON s."id" = p."subjectId"
		WHERE s."trackId" = $1 AND s."isArchived" = false AND p."isArchived" = false AND c."isArchived" = false
		ORDER BY c."order" ASC, c."id" ASC`, trackID)
	if err != nil {
		return nil, fmt.Errorf("load chapters: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Chapter, error) {
		var c Chapter
		err := row.Scan(&c.ID, &c.PaperID, &c.Name, &c.Order, &c.ExamWeight, &c.MasteryPassPercent, &c.IsFreePreview, &c.IsArchived)
		return c, err
	})
}

func loadTopics(ctx context.Context, q db.DBTX, trackID string) (map[string][]Topic, []string, error) {
	rows, err := q.Query(ctx, `
		SELECT t."id", t."chapterId"
		FROM "Topic" t
		JOIN "Chapter" c ON c."id" = t."chapterId"
		JOIN "Paper" p ON p."id" = c."paperId"
		JOIN "Subject" s ON s."id" = p."subjectId"
		WHERE s."trackId" = $1 AND s."isArchived" = false AND p."isArchived" = false
		  AND c."isArchived" = false AND t."isArchived" = false
		ORDER BY t."order" ASC, t."id" ASC`, trackID)
	if err != nil {
		return nil, nil, fmt.Errorf("load topics: %w", err)
	}
	defer rows.Close()

	byChapter := make(map[string][]Topic)
	var ids []string
	for rows.Next() {
		var id, chapterID string
		if err := rows.Scan(&id, &chapterID); err != nil {
			return nil, nil, err
		}
		byChapter[chapterID] = append(byChapter[chapterID], Topic{ID: id})
		ids = append(ids, id)
	}
	return byChapter, ids, rows.Err()
}

func loadTopicProgress(ctx context.Context, q db.DBTX, studentID string, topicIDs []string) ([]TopicProgress, error) {
	rows, err := q.Query(ctx, `
		SELECT "topicId", "readDone", "lectureDone", "solvedDone"
		FROM "TopicProgress"
		WHERE "studentId" = $1 AND "topicId" = ANY($2)`, studentID, topicIDs)
	if err != nil {
		return nil, fmt.Errorf("load topic progress: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (TopicProgress, error) {
		var p TopicProgress
		err := row.Scan(&p.TopicID, &p.ReadDone, &p.LectureDone, &p.SolvedDone)
		return p, err
	})
}

func loadChapterMasteries(ctx context.Context, q db.DBTX, studentID string, chapterIDs []string) ([]ChapterMastery, error) {
	rows, err := q.Query(ctx, `
		SELECT "chapterId", "status"::text, "markedCompleteAt", "masteredAt"
		FROM "ChapterMastery"
		WHERE "studentId" = $1 AND "chapterId" = ANY($2)`, studentID, chapterIDs)
	if err != nil {
		return nil, fmt.Errorf("load chapter mastery: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (ChapterMastery, error) {
		var m ChapterMastery
		err := row.Scan(&m.ChapterID, &m.Status, &m.MarkedCompleteAt, &m.MasteredAt)
		return m, err
	})
}
