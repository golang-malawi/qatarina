// Handlers for users endpoints
package v1

import (
	"context"
	"database/sql"
	"errors"
	"strconv"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-malawi/qatarina/internal/api/authutil"
	"github.com/golang-malawi/qatarina/internal/common"
	"github.com/golang-malawi/qatarina/internal/logging"
	"github.com/golang-malawi/qatarina/internal/logging/loggedmodule"
	"github.com/golang-malawi/qatarina/internal/schema"
	"github.com/golang-malawi/qatarina/internal/services"
	"github.com/golang-malawi/qatarina/pkg/problemdetail"
)

// ListUsers godoc
//
//	@ID				ListUsers
//	@Summary		List all Users
//	@Description	List all Users
//	@Tags			users
//	@Accept			json
//	@Produce		json
//	@Success		200	{object}	schema.CompactUserListResponse
//	@Failure		400	{object}	problemdetail.ProblemDetail
//	@Failure		500	{object}	problemdetail.ProblemDetail
//	@Router			/v1/users [get]
func ListUsers(userService services.UserService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		users, err := userService.FindAll(context.Background())
		if err != nil {
			logger.Error(loggedmodule.ApiUsers, "failed to load users", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to load users")
		}

		return c.JSON(users)
	}
}

// SearchUsers godoc
//
//	@ID				SearchUsers
//	@Summary		Search all Users
//	@Description	Search active users by name or email, for picking someone to add. Only their ID, name and email are returned.
//	@Tags			users
//	@Accept			json
//	@Produce		json
//	@Param			keyword	query		string	true	"Name or email to search for"
//	@Success		200		{object}	schema.CompactUserListResponse
//	@Failure		400	{object}	problemdetail.ProblemDetail
//	@Failure		500	{object}	problemdetail.ProblemDetail
//	@Router			/v1/users/query [get]
func SearchUsers(userService services.UserService, logger logging.Logger) fiber.Handler {
	return func(q *fiber.Ctx) error {
		keyword := q.Query("keyword", "")
		if keyword == "" {
			return problemdetail.BadRequest(q, "missing keyword parameter")
		}

		// The service reports no match as an error; that is an empty result here
		users, _ := userService.Search(q.Context(), keyword)
		// Only what's needed to pick someone: never the full user row, which
		// holds the password hash
		res := schema.CompactUserListResponse{Users: make([]schema.UserCompact, 0, len(users))}
		for _, u := range users {
			res.Users = append(res.Users, schema.UserCompact{
				ID:          int64(u.ID),
				DisplayName: u.DisplayName.String,
				Email:       u.Email,
			})
		}
		res.Total = len(res.Users)
		return q.JSON(res)
	}
}

// GetOneUser godoc
//
//	@ID				GetOneUser
//	@Summary		Get one User
//	@Description	Get one User
//	@Tags			users
//	@Accept			json
//	@Produce		json
//	@Param			userID	path		string	true	"User ID"
//	@Success		200		{object}	schema.User
//	@Failure		400		{object}	problemdetail.ProblemDetail
//	@Failure		500		{object}	problemdetail.ProblemDetail
//	@Router			/v1/users/{userID} [get]
func GetOneUser(userService services.UserService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		userID, err := c.ParamsInt("userID", 0)
		if err != nil {
			return problemdetail.BadRequest(c, "failed to parse id data in request")
		}

		user, err := userService.GetOne(c.Context(), int32(userID))
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				logger.Info("apiv1:users", "user not found", "error", err)
				return problemdetail.BadRequest(c, "no user found")
			}
			logger.Error("apiv1:users", "failed to retrieve request data", "error", err)
			return problemdetail.BadRequest(c, "failed to retrieve user")
		}
		return c.JSON(user)
	}
}

// CreateUser godoc
//
//	@ID				CreateUser
//	@Summary		Create a new User
//	@Description	Create a new User
//	@Tags			users
//	@Accept			json
//	@Produce		json
//	@Param			request	body		schema.NewUserRequest	true	"User data"
//	@Success		200		{object}	interface{}
//	@Failure		400		{object}	problemdetail.ProblemDetail
//	@Failure		500		{object}	problemdetail.ProblemDetail
//	@Router			/v1/users [post]
func CreateUser(userService services.UserService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		request := new(schema.NewUserRequest)
		if validationErrors, err := common.ParseBodyThenValidate(c, request); err != nil {
			if validationErrors {
				return problemdetail.ValidationErrors(c, "invalid data in request", err)
			}
			logger.Error("apiv1:users", "failed to parse request data", "error", err)
			return problemdetail.BadRequest(c, "failed to parse data in request")
		}

		_, err := userService.Create(context.Background(), request)
		if err != nil {
			if errors.Is(err, services.ErrEmailAlreadyInUse) {
				return problemdetail.BadRequest(c, err.Error())
			}
			logger.Error("api-users", "failed to process request", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to process request")
		}

		return c.JSON(fiber.Map{
			"message": "User created",
		})
	}
}

// UpdateUser godoc
//
//	@ID				UpdateUser
//	@Summary		Update a User
//	@Description	Update a User
//	@Tags			users
//	@Accept			json
//	@Produce		json
//	@Param			userID	path		string		true	"User ID"
//	@Param			request	body		schema.UpdateUserRequest	true	"User ID"
//	@Success		200		{object}	interface{}
//	@Failure		400		{object}	problemdetail.ProblemDetail
//	@Failure		500		{object}	problemdetail.ProblemDetail
//	@Router			/v1/users/{userID} [post]
func UpdateUser(userService services.UserService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		request := new(schema.UpdateUserRequest)
		if validationErrors, err := common.ParseBodyThenValidate(c, request); err != nil {
			if validationErrors {
				return problemdetail.ValidationErrors(c, "invalid data in request", err)
			}
			logger.Error("apiv1:users", "failed to parse request data", "error", err)
			return problemdetail.BadRequest(c, "failed to parse data in request")
		}
		userID, err := c.ParamsInt("userID", 0)
		if err != nil {
			return problemdetail.BadRequest(c, "failed to pass id data in request")
		}
		request.ID = int32(userID)
		_, err = userService.Update(c.Context(), *request)
		if err != nil {
			logger.Error("apiv1:users", "failed to process request", "error", err)
			return problemdetail.BadRequest(c, "failed to process request")
		}
		return c.JSON(fiber.Map{
			"message": "User updated successfully",
		})
	}
}

// InviteUser godoc
//
//	@ID				InviteUser
//	@Summary		Invite a User by email
//	@Description	Invite a User by email
//	@Tags			users
//	@Accept			json
//	@Produce		json
//	@Param			email	path		string		true	"User's email"
//	@Param			request	body		interface{}	true	"User invite data"
//	@Success		200		{object}	interface{}
//	@Failure		400		{object}	problemdetail.ProblemDetail
//	@Failure		500		{object}	problemdetail.ProblemDetail
//	@Router			/v1/users/invite/{email} [post]
func InviteUser(userSevice services.UserService) fiber.Handler {
	return func(c *fiber.Ctx) error {
		receiverEmail := c.Params("email")
		if receiverEmail == "" {
			return problemdetail.BadRequest(c, "No email address in request")
		}
		senderEmail := authutil.GetAuthUserEmail(c)
		if senderEmail == "" {
			return problemdetail.BadRequest(c, "Sender not auntheticated")
		}

		err := userSevice.Invite(c.Context(), senderEmail, receiverEmail)
		if err != nil {
			return problemdetail.BadRequest(c, "failed to send invite")
		}
		return c.JSON(fiber.Map{
			"message": "Invite sent",
		})
	}
}

// DeleteUser godoc
//
//	@ID				DeleteUser
//	@Summary		Deactivate a user
//	@Description	Deactivate (soft delete) a user. The user can no longer log in and is hidden from user lists.
//	@Description	Their project memberships end, and the projects they own are settled first: a user deleting
//	@Description	their own account must transfer projects that have other members, and may delete or keep
//	@Description	(as inactive) projects where they are the only member. A super admin deleting someone else
//	@Description	must choose a new owner from each project's admins, or becomes the owner when there is none.
//	@Tags			users
//	@Accept			json
//	@Produce		json
//	@Param			userID	path		string					true	"User ID"
//	@Param			request	body		schema.DeleteUserRequest	false	"What happens to the projects the user owns"
//	@Success		200		{object}	interface{}
//	@Failure		400		{object}	problemdetail.ProblemDetail
//	@Failure		403		{object}	problemdetail.ProblemDetail
//	@Failure		404		{object}	problemdetail.ProblemDetail
//	@Failure		409		{object}	problemdetail.ProblemDetail
//	@Failure		500		{object}	problemdetail.ProblemDetail
//	@Router			/v1/users/{userID} [delete]
func DeleteUser(accessService services.AccessService, logger logging.Logger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		userIDParam := c.Params("userID")
		userID, err := strconv.Atoi(userIDParam)
		if err != nil {
			logger.Error("Failed to retrieve user id", "error", err)
			return problemdetail.BadRequest(c, "failed to process request id")
		}

		var request schema.DeleteUserRequest
		if len(c.Body()) > 0 {
			if _, err := common.ParseBodyThenValidate(c, &request); err != nil {
				return problemdetail.ValidationErrors(c, "invalid data in the request", err)
			}
		}

		// Only the account owner or a super admin may deactivate an account;
		// the access service checks it along with the owned projects.
		callerID := authutil.GetAuthUserID(c)
		err = accessService.DeleteUser(c.Context(), callerID, int64(userID), &request)
		if err != nil {
			var ruleErr *services.AccessRuleError
			switch {
			case errors.As(err, &ruleErr):
				return problemdetail.Conflict(c, ruleErr.Message)
			case errors.Is(err, services.ErrForbidden):
				return problemdetail.Forbidden(c, "only the account owner or a super admin can deactivate this user")
			case errors.Is(err, services.ErrNotFound):
				return problemdetail.NotFound(c, "user not found or already deactivated")
			}
			logger.Error("apiv1:users", "failed to delete user", "error", err)
			return problemdetail.ServerErrorProblem(c, "failed to delete user")
		}

		return c.JSON(fiber.Map{
			"message": "User deleted successfully",
			"userID":  userID,
		})
	}
}
