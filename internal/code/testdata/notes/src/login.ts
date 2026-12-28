export function requireLogin(req, res, next) {
  return req.session ? next() : res.sendStatus(401);
}
