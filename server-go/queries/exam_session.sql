-- name: UpsertExamSession :one
insert into fr_exam_session (id, student_id, exam_id, joined_at, last_seen)
values (uuidv7(), $1, $2, $3, $3)
on conflict (exam_id, student_id) do update set
    student_id = excluded.student_id,
    exam_id = excluded.exam_id,
    last_seen = now()
returning *;

-- name: UpdateExamSessionLastSeen :one
update fr_exam_session set
    last_seen = $2
where id = $1
returning *;

-- name: FindExamSessionById :one
select * from fr_exam_session
where id = $1;

-- name: FindExamSessionsByExam :many
select * from fr_exam_session
where exam_id = $1;
