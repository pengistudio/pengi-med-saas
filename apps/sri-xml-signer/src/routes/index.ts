import { Router } from "express";
import { healthHandler } from "../handlers/health.handler";
import {
	authorizeHandler,
	signHandler,
	validateHandler,
} from "../handlers/signer.handler";
import { asyncHandler } from "../middleware/error.middleware";

const router = Router();

router.get("/health", healthHandler);

router.post("/sign", asyncHandler(signHandler));

router.post("/validate/:env", asyncHandler(validateHandler));
router.post("/authorization/:env", asyncHandler(authorizeHandler));

router.all("/{*splat}", (_req, res) => {
	res.status(404).json({
		status: "NOT_FOUND",
		message: "Ruta no encontrada",
		statusCode: 404,
	});
});

export default router;
