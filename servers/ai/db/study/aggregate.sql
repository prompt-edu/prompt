-- Anonymized aggregate of the AI audit data for the evaluation study.
-- How to run it and what the columns mean: docs/admin/ai_study_aggregate.md
\set ON_ERROR_STOP on
\if :{?from}
\else
  \set from -infinity
\endif
\if :{?to}
\else
  \set to infinity
\endif
\if :{?min_tutors}
\else
  \set min_tutors 5
\endif

WITH study_call AS (
    SELECT id,
           course_phase_id,
           actor_id,
           feature,
           coalesce(template, '')         AS template,
           coalesce(template_version, '') AS template_version,
           coalesce(requested_model, '')  AS model,
           outcome,
           prompt_tokens,
           completion_tokens,
           extract(epoch FROM first_token_at - requested_at)::float8 * 1000 AS first_token_ms,
           extract(epoch FROM completed_at - requested_at)::float8 * 1000   AS total_ms,
           (SELECT min(created_at) FROM ai_call_event WHERE call_id = ai_call.id AND type = 'shown') AS shown_at
    FROM ai_call
    WHERE requested_at >= :'from'::timestamptz
      AND requested_at < :'to'::timestamptz
),
-- A course phase with too few tutors is counted under 'other'.
phase AS (
    SELECT feature, template, template_version, model, course_phase_id,
           CASE WHEN count(DISTINCT actor_id) >= :min_tutors THEN course_phase_id::text ELSE 'other' END AS course_phase
    FROM study_call
    GROUP BY feature, template, template_version, model, course_phase_id
),
calls AS (
    SELECT *
    FROM study_call
             JOIN phase USING (feature, template, template_version, model, course_phase_id)
),
decision AS (
    SELECT call_id,
           type,
           created_at,
           CASE WHEN type = 'edited' THEN (data ->> 'editDistance')::int END AS edit_distance
    FROM ai_call_event
    WHERE type IN ('accepted', 'edited', 'rejected')
),
call_stats AS (
    SELECT feature, template, template_version, model, coalesce(course_phase, 'all') AS course_phase,
           count(DISTINCT actor_id)                         AS tutors,
           count(*)                                         AS calls,
           count(*) FILTER (WHERE outcome = 'success')      AS calls_success,
           count(*) FILTER (WHERE outcome = 'error')        AS calls_error,
           count(*) FILTER (WHERE outcome = 'timeout')      AS calls_timeout,
           count(*) FILTER (WHERE outcome = 'cancelled')    AS calls_cancelled,
           count(*) FILTER (WHERE outcome = 'denied')       AS calls_denied,
           count(*) FILTER (WHERE outcome = 'pending')      AS calls_pending,
           count(shown_at)                                  AS calls_shown,
           count(*) FILTER (WHERE EXISTS (SELECT 1 FROM decision WHERE call_id = calls.id)) AS calls_decided,
           round(percentile_cont(0.5) WITHIN GROUP (ORDER BY first_token_ms) FILTER (WHERE outcome = 'success')) AS first_token_ms_p50,
           round(percentile_cont(0.9) WITHIN GROUP (ORDER BY first_token_ms) FILTER (WHERE outcome = 'success')) AS first_token_ms_p90,
           round(percentile_cont(0.5) WITHIN GROUP (ORDER BY total_ms) FILTER (WHERE outcome = 'success'))       AS total_ms_p50,
           round(percentile_cont(0.9) WITHIN GROUP (ORDER BY total_ms) FILTER (WHERE outcome = 'success'))       AS total_ms_p90,
           sum(prompt_tokens)                                                   AS prompt_tokens_sum,
           round(percentile_cont(0.5) WITHIN GROUP (ORDER BY prompt_tokens))    AS prompt_tokens_p50,
           sum(completion_tokens)                                               AS completion_tokens_sum,
           round(percentile_cont(0.5) WITHIN GROUP (ORDER BY completion_tokens)) AS completion_tokens_p50
    FROM calls
    GROUP BY GROUPING SETS ((feature, template, template_version, model),
                            (feature, template, template_version, model, course_phase))
),
decision_stats AS (
    SELECT feature, template, template_version, model, coalesce(course_phase, 'all') AS course_phase,
           count(*) FILTER (WHERE type = 'accepted') AS accepted,
           count(*) FILTER (WHERE type = 'edited')   AS edited,
           count(*) FILTER (WHERE type = 'rejected') AS rejected,
           round(percentile_cont(0.25) WITHIN GROUP (ORDER BY edit_distance)::numeric, 1) AS edit_distance_p25,
           round(percentile_cont(0.5) WITHIN GROUP (ORDER BY edit_distance)::numeric, 1) AS edit_distance_p50,
           round(percentile_cont(0.75) WITHIN GROUP (ORDER BY edit_distance)::numeric, 1) AS edit_distance_p75,
           round(percentile_cont(0.9) WITHIN GROUP (ORDER BY edit_distance)::numeric, 1) AS edit_distance_p90,
           count(*) FILTER (WHERE edit_distance <= 10)               AS edited_up_to_10_chars,
           count(*) FILTER (WHERE edit_distance BETWEEN 11 AND 50)   AS edited_11_to_50_chars,
           count(*) FILTER (WHERE edit_distance BETWEEN 51 AND 100)  AS edited_51_to_100_chars,
           count(*) FILTER (WHERE edit_distance > 100)               AS edited_over_100_chars,
           round(percentile_cont(0.5) WITHIN GROUP (ORDER BY extract(epoch FROM decision.created_at - shown_at)::float8)::numeric, 1) AS decision_seconds_p50,
           round(percentile_cont(0.9) WITHIN GROUP (ORDER BY extract(epoch FROM decision.created_at - shown_at)::float8)::numeric, 1) AS decision_seconds_p90
    FROM calls
             JOIN decision ON decision.call_id = calls.id
    GROUP BY GROUPING SETS ((feature, template, template_version, model),
                            (feature, template, template_version, model, course_phase))
),
student_stats AS (
    SELECT feature, template, template_version, model, course_phase,
           count(*)                                    AS students,
           count(*) FILTER (WHERE successful_calls > 1) AS students_with_repeated_calls
    FROM (SELECT feature, template, template_version, model, coalesce(course_phase, 'all') AS course_phase,
                 count(*) FILTER (WHERE outcome = 'success') AS successful_calls
          FROM calls
                   JOIN ai_call_subject subject ON subject.call_id = calls.id
          GROUP BY GROUPING SETS ((feature, template, template_version, model, course_participation_id),
                                  (feature, template, template_version, model, course_phase, course_participation_id))) per_student
    GROUP BY feature, template, template_version, model, course_phase
),
-- Withholds the phase rows when one of them is too small, so it cannot be derived from the 'all' row.
checked AS (
    SELECT *,
           bool_and(tutors >= :min_tutors) OVER (PARTITION BY feature, template, template_version, model) AS phases_allowed
    FROM call_stats
)
SELECT feature,
       template,
       template_version,
       model,
       course_phase,
       tutors,
       coalesce(students, 0)                     AS students,
       coalesce(students_with_repeated_calls, 0) AS students_with_repeated_calls,
       calls,
       calls_success,
       calls_error,
       calls_timeout,
       calls_cancelled,
       calls_denied,
       calls_pending,
       calls_shown,
       calls_decided,
       coalesce(accepted, 0) AS accepted,
       coalesce(edited, 0)   AS edited,
       coalesce(rejected, 0) AS rejected,
       round(accepted::numeric / (accepted + edited + rejected), 3) AS accepted_rate,
       round(edited::numeric / (accepted + edited + rejected), 3)   AS edited_rate,
       round(rejected::numeric / (accepted + edited + rejected), 3) AS rejected_rate,
       edit_distance_p25,
       edit_distance_p50,
       edit_distance_p75,
       edit_distance_p90,
       coalesce(edited_up_to_10_chars, 0)  AS edited_up_to_10_chars,
       coalesce(edited_11_to_50_chars, 0)  AS edited_11_to_50_chars,
       coalesce(edited_51_to_100_chars, 0) AS edited_51_to_100_chars,
       coalesce(edited_over_100_chars, 0)  AS edited_over_100_chars,
       decision_seconds_p50,
       decision_seconds_p90,
       first_token_ms_p50,
       first_token_ms_p90,
       total_ms_p50,
       total_ms_p90,
       prompt_tokens_sum,
       prompt_tokens_p50,
       completion_tokens_sum,
       completion_tokens_p50
FROM checked
         LEFT JOIN decision_stats USING (feature, template, template_version, model, course_phase)
         LEFT JOIN student_stats USING (feature, template, template_version, model, course_phase)
WHERE tutors >= :min_tutors
  AND (course_phase = 'all' OR phases_allowed)
ORDER BY feature, template, template_version, model, course_phase <> 'all', course_phase;
