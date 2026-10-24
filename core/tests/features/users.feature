@core @users
Feature: Users and roles

  Background:
    Given an empty data folder
    And VaniCMS starts with the shop plugin
    And setup is completed

  Scenario: An administrator adds an editor who manages the shop but not the settings
    When the owner adds the user "Lan Editor" with email "editor@example.com" and role "editor" and password "editor pass 42"
    And the editor logs in with "editor@example.com" and "editor pass 42"
    Then the editor opens "/admin/shop/products" and gets 200
    And the editor opens "/admin/shop/orders" and gets 200
    And the editor opens "/admin/appearance" and gets 403
    And the editor opens "/admin/users" and gets 403
    And the editor opens "/admin/backup" and gets 403

  Scenario: An editor cannot add users
    When the owner adds the user "Lan Editor" with email "editor@example.com" and role "editor" and password "editor pass 42"
    And the editor logs in with "editor@example.com" and "editor pass 42"
    And the editor tries to add a user "Second" with email "second@example.com" and role "admin" and password "second pass 42"
    Then the response status is 403

  Scenario: A disabled user cannot sign in, and their session stops working
    When the owner adds the user "Lan Editor" with email "editor@example.com" and role "editor" and password "editor pass 42"
    And the editor logs in with "editor@example.com" and "editor pass 42"
    And the owner disables the user "editor@example.com"
    Then the editor opens "/admin/shop/products" and gets 303
    And a visitor logs in as "editor@example.com" with "editor pass 42" and gets 401

  Scenario: An administrator cannot disable their own account
    When the owner tries to disable the user "owner@example.com"
    Then the response status is 422

  Scenario: The owner lists the people who can sign in
    When the owner adds the user "Lan Editor" with email "editor@example.com" and role "editor" and password "editor pass 42"
    Then GET "/admin/users" returns 200 containing "editor@example.com"

  Scenario: The owner makes an editor an administrator, who can then open the users
    When the owner adds the user "Lan Editor" with email "editor@example.com" and role "editor" and password "editor pass 42"
    And the editor logs in with "editor@example.com" and "editor pass 42"
    And the editor opens "/admin/users" and gets 403
    And the owner changes the role of "editor@example.com" to "admin"
    Then the editor opens "/admin/users" and gets 200

  Scenario: An administrator cannot change their own role
    When the owner tries to change the role of "owner@example.com" to "editor"
    Then the response status is 422

  Scenario: A role must be administrator or editor
    When the owner adds the user "Lan Editor" with email "editor@example.com" and role "editor" and password "editor pass 42"
    And the owner tries to change the role of "editor@example.com" to "superuser"
    Then the response status is 422

  Scenario: A signed-in user who logs out can no longer open the admin
    When the owner logs out
    And I visit "/admin"
    Then I am redirected to "/login"

  @concurrency
  Scenario: Two administrators who demote each other at the same moment cannot leave none
    When the owner adds the user "Second Admin" with email "second@example.com" and role "admin" and password "second pass 42"
    And a second administrator logs in with "second@example.com" and "second pass 42"
    Then the two administrators demote each other 200 times at the same moment
