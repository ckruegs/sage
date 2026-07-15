// MongoDB initialization script
// Creates the sage_user with readWrite access on the sage database

db = db.getSiblingDB('sage');

db.createUser({
  user: 'sage_user',
  pwd: 'password',
  roles: [
    { role: 'readWrite', db: 'sage' }
  ]
});

db.createCollection('certificates');
db.createCollection('users');

print('✅ Sage database initialized');
