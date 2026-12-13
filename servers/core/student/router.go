package student

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	sdkUtils "github.com/prompt-edu/prompt-sdk/utils"
	"github.com/prompt-edu/prompt/servers/core/permissionValidation"
	"github.com/prompt-edu/prompt/servers/core/student/studentDTO"
	log "github.com/sirupsen/logrus"
)

// RegisterRoutes mounts the student endpoints on the given router group.
func RegisterRoutes(routerGroup *gin.RouterGroup, service *StudentService, authMiddleware func() gin.HandlerFunc) {
	setupStudentRouter(routerGroup, service, authMiddleware, permissionValidation.CheckAccessControlByRole)
}

func setupStudentRouter(router *gin.RouterGroup, s *StudentService, authMiddleware func() gin.HandlerFunc, permissionRoleMiddleware func(allowedRoles ...string) gin.HandlerFunc) {
	student := router.Group("/students", authMiddleware())
	student.GET("/with-courses", permissionRoleMiddleware(permissionValidation.PromptAdmin, permissionValidation.PromptLecturer), s.getAllStudentsWithCourses)
	student.GET("/search/:searchString", permissionRoleMiddleware(permissionValidation.PromptAdmin, permissionValidation.PromptLecturer), s.searchStudents)
	student.GET("/:uuid", permissionRoleMiddleware(permissionValidation.PromptAdmin, permissionValidation.PromptLecturer), s.getStudentByID)
	student.GET("/", permissionRoleMiddleware(permissionValidation.PromptAdmin, permissionValidation.PromptLecturer), s.getAllStudents)
	student.POST("/", permissionRoleMiddleware(permissionValidation.PromptAdmin, permissionValidation.PromptLecturer), s.createStudent)
	student.PUT("/:uuid", permissionRoleMiddleware(permissionValidation.PromptAdmin, permissionValidation.PromptLecturer), s.updateStudent)
	student.GET("/:uuid/enrollments", permissionRoleMiddleware(permissionValidation.PromptAdmin, permissionValidation.PromptLecturer, permissionValidation.CourseLecturer, permissionValidation.CourseEditor, permissionValidation.OrgAdmin), s.getStudentEnrollments)
}

// getAllStudents godoc
// @Summary Get all students
// @Description Get a list of all students
// @Tags students
// @Produce json
// @Success 200 {array} studentDTO.Student
// @Failure 500 {object} utils.ErrorResponse
// @Router /students/ [get]
func (s *StudentService) getAllStudents(c *gin.Context) {
	students, err := s.GetAllStudents(c)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}

	c.IndentedJSON(http.StatusOK, students)
}

// getAllStudentsWithCourses() godoc
// @Summary Get all students with courses
// @Description Get a list of all students with the property 'courses' a list of courses that the student is taking part of or was
// @Tags students
// @Produce json
// @Success 200 {array} studentDTO.StudentWithCourseParticipationsDTO
// @Failure 500 {object} utils.ErrorResponse
// @Router /students/with-courses [get]
func (s *StudentService) getAllStudentsWithCourses(c *gin.Context) {
	studentsWithCourses, err := s.GetAllStudentsWithCourses(c)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}

	c.IndentedJSON(http.StatusOK, studentsWithCourses)
}

// getStudentByID godoc
// @Summary Get student by ID
// @Description Get a student by UUID
// @Tags students
// @Produce json
// @Param uuid path string true "Student UUID"
// @Success 200 {object} studentDTO.Student
// @Failure 400 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Router /students/{uuid} [get]
func (s *StudentService) getStudentByID(c *gin.Context) {
	id, err := uuid.Parse(c.Param("uuid"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	student, err := s.GetStudentByID(c, id)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}
	c.IndentedJSON(http.StatusOK, student)
}

// createStudent godoc
// @Summary Create a student
// @Description Create a new student
// @Tags students
// @Accept json
// @Produce json
// @Param student body studentDTO.CreateStudent true "Student to create"
// @Success 201 {object} studentDTO.Student
// @Failure 400 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Router /students/ [post]
func (s *StudentService) createStudent(c *gin.Context) {
	var newStudent studentDTO.CreateStudent
	if err := c.BindJSON(&newStudent); err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	// validate student
	if err := Validate(newStudent); err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	student, err := s.CreateStudent(c, nil, newStudent)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}

	c.IndentedJSON(http.StatusCreated, student)
}

// updateStudent godoc
// @Summary Update a student
// @Description Update an existing student by UUID
// @Tags students
// @Accept json
// @Produce json
// @Param uuid path string true "Student UUID"
// @Param student body studentDTO.CreateStudent true "Student to update"
// @Success 200 {object} studentDTO.Student
// @Failure 400 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Router /students/{uuid} [put]
func (s *StudentService) updateStudent(c *gin.Context) {
	id, err := uuid.Parse(c.Param("uuid"))
	if err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	var updateStudent studentDTO.CreateStudent
	if err := c.BindJSON(&updateStudent); err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	// make sure that the UUID matches
	if id != updateStudent.ID {
		sdkUtils.HandleError(c, http.StatusBadRequest, errors.New("UUID in URL does not match UUID in body"))
		return
	}

	// validate student
	if err := Validate(updateStudent); err != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, err)
		return
	}

	student, err := s.UpdateStudent(c, nil, id, updateStudent)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}

	c.IndentedJSON(http.StatusOK, student)
}

// searchStudents godoc
// @Summary Search students
// @Description Search students by a search string
// @Tags students
// @Produce json
// @Param searchString path string true "Search string"
// @Success 200 {array} studentDTO.Student
// @Failure 500 {object} utils.ErrorResponse
// @Router /students/search/{searchString} [get]
func (s *StudentService) searchStudents(c *gin.Context) {
	searchString := c.Param("searchString")

	students, err := s.SearchStudents(c, searchString)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}
	c.IndentedJSON(http.StatusOK, students)
}

// getStudentEnrollments godoc
// @Summary Get student enrollments by ID
// @Description Get all of a students enrollments, provide student UUID
// @Tags students
// @Produce json
// @Param uuid path string true "Student UUID"
// @Success 200 {object} studentDTO.StudentEnrollmentsDTO
// @Failure 400 {object} utils.ErrorResponse
// @Failure 500 {object} utils.ErrorResponse
// @Router /students/{uuid}/enrollments [get]
func (s *StudentService) getStudentEnrollments(c *gin.Context) {
	id, parseErr := uuid.Parse(c.Param("uuid"))
	if parseErr != nil {
		sdkUtils.HandleError(c, http.StatusBadRequest, parseErr)
		return
	}

	rolesVal, exists := c.Get("userRoles")
	if !exists {
		sdkUtils.HandleError(c, http.StatusForbidden, errors.New("missing user roles"))
		return
	}
	userRoles, ok := rolesVal.(map[string]bool)
	if !ok {
		sdkUtils.HandleError(c, http.StatusInternalServerError, errors.New("invalid roles format in context"))
		return
	}

	issuedAt, err := permissionValidation.TokenIssuedAt(c)
	if err != nil {
		log.Error(err)
		sdkUtils.HandleError(c, http.StatusInternalServerError, errors.New("failed to get student enrollments"))
		return
	}
	ownOrgs, err := permissionValidation.OwnOrgs(c, s.queries, userRoles, issuedAt)
	if err != nil {
		log.Error(err)
		sdkUtils.HandleError(c, http.StatusInternalServerError, errors.New("failed to get student enrollments"))
		return
	}

	studentEnrollments, err := s.GetStudentEnrollmentsByID(c, id)
	if err != nil {
		sdkUtils.HandleError(c, http.StatusInternalServerError, err)
		return
	}

	studentEnrollments = FilterEnrollmentsToAccessibleCourses(studentEnrollments, userRoles, permissionValidation.OwnOrgIDs(ownOrgs, permissionValidation.OrgAdmin))
	c.IndentedJSON(http.StatusOK, studentEnrollments)
}
